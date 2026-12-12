package network_interface

import (
	"strings"
	"testing"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2/types"
)

func TestCheckDetached(t *testing.T) {
	tests := []struct {
		name    string
		eni     types.NetworkInterface
		wantErr string
	}{
		{
			name: "detached interface can be deleted",
			eni:  types.NetworkInterface{NetworkInterfaceId: awssdk.String("eni-1"), Status: types.NetworkInterfaceStatusAvailable},
		},
		{
			name: "interface attached to an instance names the instance",
			eni: types.NetworkInterface{
				NetworkInterfaceId: awssdk.String("eni-2"),
				Status:             types.NetworkInterfaceStatusInUse,
				Description:        awssdk.String("aws-K8S-i-0abc"),
				Attachment:         &types.NetworkInterfaceAttachment{InstanceId: awssdk.String("i-0abc")},
			},
			wantErr: "in use by instance i-0abc",
		},
		{
			name: "interface of a managed service names its description",
			eni: types.NetworkInterface{
				NetworkInterfaceId: awssdk.String("eni-3"),
				Status:             types.NetworkInterfaceStatusInUse,
				Description:        awssdk.String("ELB net/demo/0123"),
				Attachment:         &types.NetworkInterfaceAttachment{},
			},
			wantErr: "in use by ELB net/demo/0123",
		},
		{
			name:    "interface that is detaching is not deleted yet",
			eni:     types.NetworkInterface{NetworkInterfaceId: awssdk.String("eni-4"), Status: types.NetworkInterfaceStatusDetaching},
			wantErr: `is "detaching", in use by another resource`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkDetached(tt.eni)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
