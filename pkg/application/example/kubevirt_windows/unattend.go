package kubevirt_windows

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strings"
)

// The name of the machine, of its volume and of the Secret with its answer file.
const name = "windows"

// What Windows runs at the first logon, one command each, in this order.
//
// The driver comes first: until it is installed the machine has no network. The CD with the drivers has a
// directory per device and per release of Windows, and the letter of the CD is not known, so the command looks for
// the directory on every drive.
const (
	installDriver = `$d = Get-PSDrive -PSProvider FileSystem | ForEach-Object { Join-Path $_.Root 'NetKVM' } | ` +
		`Where-Object { Test-Path $_ } | Select-Object -First 1; ` +
		`$v = @('2k25','2k22') | Where-Object { Test-Path (Join-Path $d $_) } | Select-Object -First 1; ` +
		`pnputil /add-driver (Join-Path $d ($v + '\amd64\netkvm.inf')) /install`

	// IIS, and a page that says which Windows answers: the proof that the answer is of the machine.
	webServer = `Install-WindowsFeature Web-Server; $os = (Get-CimInstance Win32_OperatingSystem).Caption; ` +
		`Set-Content C:\inetpub\wwwroot\index.html ('<h1>Hello from a Windows virtual machine on Amazon EKS</h1><p>' ` +
		`+ $os + ', host ' + $env:COMPUTERNAME + '</p>')`

	remoteDesktop = `Set-ItemProperty 'HKLM:\System\CurrentControlSet\Control\Terminal Server' -Name fDenyTSConnections -Value 0; ` +
		`Enable-NetFirewallRule -DisplayGroup 'Remote Desktop'`
)

// firstLogon returns the commands for that release.
func firstLogon(r release) []string {
	commands := []string{webServer, remoteDesktop}
	if r.Virtio {
		commands = append([]string{installDriver}, commands...)
	}

	return commands
}

func escape(text string) string {
	var b bytes.Buffer
	// EscapeText only fails when the writer does, and a buffer does not.
	_ = xml.EscapeText(&b, []byte(text))

	return b.String()
}

// Unattend is the answer file of the setup of Windows. The image of Microsoft is a Windows that was installed and
// not set up: at its first boot it asks for a language, a license agreement and a password. With this file on a
// CD it asks nothing: it sets the password of the Administrator, logs on once, and runs the commands.
func (o *Options) Unattend() string {
	var commands strings.Builder
	for n, command := range firstLogon(o.Release()) {
		line := fmt.Sprintf(`powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "%s"`, command)
		fmt.Fprintf(&commands, `
        <SynchronousCommand wcm:action="add">
          <Order>%d</Order>
          <CommandLine>%s</CommandLine>
        </SynchronousCommand>`, n+1, escape(line))
	}
	password := escape(o.AdminPassword)

	return fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<unattend xmlns="urn:schemas-microsoft-com:unattend" xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State">
  <settings pass="specialize">
    <component name="Microsoft-Windows-Shell-Setup" processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS">
      <ComputerName>vm-windows</ComputerName>
      <TimeZone>UTC</TimeZone>
    </component>
  </settings>
  <settings pass="oobeSystem">
    <component name="Microsoft-Windows-International-Core" processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS">
      <InputLocale>en-US</InputLocale>
      <SystemLocale>en-US</SystemLocale>
      <UILanguage>en-US</UILanguage>
      <UserLocale>en-US</UserLocale>
    </component>
    <component name="Microsoft-Windows-Shell-Setup" processorArchitecture="amd64" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS">
      <OOBE>
        <HideEULAPage>true</HideEULAPage>
        <HideLocalAccountScreen>true</HideLocalAccountScreen>
        <HideOnlineAccountScreens>true</HideOnlineAccountScreens>
        <HideWirelessSetupInOOBE>true</HideWirelessSetupInOOBE>
        <ProtectYourPC>3</ProtectYourPC>
        <SkipMachineOOBE>true</SkipMachineOOBE>
        <SkipUserOOBE>true</SkipUserOOBE>
      </OOBE>
      <UserAccounts>
        <AdministratorPassword>
          <Value>%s</Value>
          <PlainText>true</PlainText>
        </AdministratorPassword>
      </UserAccounts>
      <AutoLogon>
        <Enabled>true</Enabled>
        <Username>Administrator</Username>
        <Password>
          <Value>%s</Value>
          <PlainText>true</PlainText>
        </Password>
        <LogonCount>1</LogonCount>
      </AutoLogon>
      <FirstLogonCommands>%s
      </FirstLogonCommands>
    </component>
  </settings>
</unattend>
`, password, password, commands.String())
}

// What the example is:
//
//   - A Secret with the answer file, which KubeVirt gives to the machine as a CD. It has the password, so it is a
//     Secret and not a ConfigMap.
//   - A DataVolume: the importer downloads the image of Microsoft, about 10 GB, and writes it as a file in an EBS
//     volume. A file, because the importer does not run as root and cannot open a raw EBS device on the nodes of
//     EKS ("blockdev: cannot open /dev/cdi-block-volume: Permission denied", seen on 2026-12-26). The volume is
//     created when KubeVirt has chosen the node of the machine, in the Availability Zone of that node: the
//     StorageClass of EKS waits for the first consumer, and KubeVirt is that consumer for the DataVolume of a
//     machine. Asked for at once, the volume was created in any zone, and on 2026-12-26 that was not the zone
//     of the only node that can run a machine: the machine stayed ErrorUnschedulable with its disk ready.
//   - A VirtualMachine that boots from that volume, with a SATA disk, which Windows knows with no driver.
//   - A Service that selects the machine by a label, for its web server and for Remote Desktop.
//
// The machine has the address of its Pod (masquerade), so NetworkPolicies and Services apply to it as to any Pod.
const manifestTemplate = `---
apiVersion: v1
kind: Secret
metadata:
  name: ` + name + `-unattend
  namespace: {{ .Namespace }}
stringData:
  Unattend.xml: |
{{ .Unattend | indent 4 }}
---
apiVersion: cdi.kubevirt.io/v1beta1
kind: DataVolume
metadata:
  name: ` + name + `
  namespace: {{ .Namespace }}
spec:
  source:
    http:
      url: {{ .ImageURL }}
  storage:
    volumeMode: Filesystem
    accessModes:
    - ReadWriteOnce
    resources:
      requests:
        storage: {{ .DiskSize }}
---
apiVersion: kubevirt.io/v1
kind: VirtualMachine
metadata:
  name: ` + name + `
  namespace: {{ .Namespace }}
spec:
  runStrategy: Always
  template:
    metadata:
      labels:
        app: vm-windows
    spec:
      domain:
        cpu:
          cores: 2
        memory:
          guest: {{ .Memory }}
        {{- if .Release.UEFI }}
        firmware:
          bootloader:
            efi:
              secureBoot: false
        {{- end }}
        features:
          acpi: {}
          apic: {}
          hyperv:
            relaxed: {}
            vapic: {}
            spinlocks:
              spinlocks: 8191
        clock:
          utc: {}
          timer:
            hpet:
              present: false
            pit:
              tickPolicy: delay
            rtc:
              tickPolicy: catchup
            hyperv: {}
        devices:
          disks:
          - name: system
            bootOrder: 1
            disk:
              bus: sata
          - name: answers
            cdrom:
              bus: sata
          {{- if .Release.Virtio }}
          - name: drivers
            cdrom:
              bus: sata
          {{- end }}
          interfaces:
          - name: default
            masquerade: {}
            model: {{ if .Release.Virtio }}virtio{{ else }}e1000e{{ end }}
        resources:
          requests:
            memory: {{ .Memory }}
      networks:
      - name: default
        pod: {}
      volumes:
      - name: system
        dataVolume:
          name: ` + name + `
      - name: answers
        sysprep:
          secret:
            name: ` + name + `-unattend
      {{- if .Release.Virtio }}
      - name: drivers
        containerDisk:
          image: {{ .DriversImage }}
      {{- end }}
---
apiVersion: v1
kind: Service
metadata:
  name: vm-windows
  namespace: {{ .Namespace }}
spec:
  type: ClusterIP
  selector:
    app: vm-windows
  ports:
  - name: http
    port: 80
    targetPort: 80
  - name: rdp
    port: 3389
    targetPort: 3389
`
