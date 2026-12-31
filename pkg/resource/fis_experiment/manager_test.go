package fis_experiment

import (
	"errors"
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/fis/types"
	"github.com/brunokktro/eksdemo/pkg/resource"
)

// fake is an account with templates and experiments, and a record of what was started and stopped.
type fake struct {
	templates   []types.ExperimentTemplateSummary
	experiments []types.ExperimentSummary
	started     []string
	startedTags map[string]string
	stopped     []string
	listErr     error
	stopErr     error
}

func (f *fake) ListExperimentTemplates() ([]types.ExperimentTemplateSummary, error) {
	return f.templates, f.listErr
}

func (f *fake) ListExperiments() ([]types.ExperimentSummary, error) {
	return f.experiments, f.listErr
}

func (f *fake) GetExperiment(id string) (*types.Experiment, error) {
	for _, e := range f.experiments {
		if awssdk.ToString(e.Id) == id {
			return &types.Experiment{Id: e.Id, State: e.State, Tags: e.Tags}, nil
		}
	}

	return nil, errors.New("ResourceNotFoundException")
}

func (f *fake) StartExperiment(templateID string, tags map[string]string) (*types.Experiment, error) {
	f.started, f.startedTags = append(f.started, templateID), tags

	return &types.Experiment{Id: awssdk.String("EXPnew")}, nil
}

func (f *fake) StopExperiment(id string) (*types.Experiment, error) {
	if f.stopErr != nil {
		return nil, f.stopErr
	}
	f.stopped = append(f.stopped, id)

	return &types.Experiment{Id: awssdk.String(id)}, nil
}

func template(id, cluster, name string) types.ExperimentTemplateSummary {
	return types.ExperimentTemplateSummary{
		Id:          awssdk.String(id),
		Description: awssdk.String("what " + name + " does"),
		Tags:        map[string]string{ClusterTag: cluster, ExperimentTag: name},
	}
}

func experiment(id, cluster, name string, status types.ExperimentStatus, age time.Duration) types.ExperimentSummary {
	return types.ExperimentSummary{
		Id:           awssdk.String(id),
		State:        &types.ExperimentState{Status: status},
		CreationTime: awssdk.Time(time.Now().Add(-age)),
		Tags:         map[string]string{ClusterTag: cluster, ExperimentTag: name},
	}
}

func options(cluster, name string) *resource.CommonOptions {
	return &resource.CommonOptions{ClusterName: cluster, Name: name}
}

// An account has the templates of every cluster, and of other people. The one that is started has the name and
// the cluster that were asked for, and its experiment carries both, or get and delete would not find it.
func TestCreateStartsTheTemplateOfTheCluster(t *testing.T) {
	account := &fake{templates: []types.ExperimentTemplateSummary{
		template("EXTother", "other", "zone-outage"),
		template("EXThalf", "demo", "half-the-nodes"),
		template("EXTzone", "demo", "zone-outage"),
		{Id: awssdk.String("EXTsomebody"), Tags: map[string]string{"team": "payments"}},
	}}
	m := &Manager{client: account}

	if err := m.Create(options("demo", "zone-outage")); err != nil {
		t.Fatal(err)
	}
	if len(account.started) != 1 || account.started[0] != "EXTzone" {
		t.Fatalf("started %v, want the template of the cluster with that name", account.started)
	}
	if account.startedTags[ClusterTag] != "demo" || account.startedTags[ExperimentTag] != "zone-outage" {
		t.Errorf("the experiment does not carry its cluster and its name: %v", account.startedTags)
	}
}

func TestCreateSaysWhatTheClusterHas(t *testing.T) {
	account := &fake{templates: []types.ExperimentTemplateSummary{
		template("EXTzone", "demo", "zone-outage"),
		template("EXThalf", "demo", "half-the-nodes"),
		template("EXTother", "other", "node-reboot"),
	}}
	m := &Manager{client: account}

	// A name that the cluster does not have: the error lists the ones it has, and not the ones of another cluster.
	err := m.Create(options("demo", "zone-outtage"))
	if err == nil || !strings.Contains(err.Error(), "half-the-nodes, zone-outage") || strings.Contains(err.Error(), "node-reboot") {
		t.Errorf("a name with a typo: %v", err)
	}

	// A cluster with no template: the error says what creates them.
	err = m.Create(options("empty", "zone-outage"))
	if err == nil || !strings.Contains(err.Error(), "eksdemo install example-zone-outage -c empty") {
		t.Errorf("a cluster with no template: %v", err)
	}
	if len(account.started) != 0 {
		t.Errorf("something was started: %v", account.started)
	}

	account.listErr = errors.New("AccessDeniedException")
	if err := m.Create(options("demo", "zone-outage")); err == nil || !strings.Contains(err.Error(), "AccessDenied") {
		t.Errorf("a list that fails is not an empty list: %v", err)
	}
}

// One experiment at a time on a cluster. An experiment of another cluster, or one that has ended, does not count.
func TestCreateRefusesASecondExperimentOnTheCluster(t *testing.T) {
	templates := []types.ExperimentTemplateSummary{template("EXTzone", "demo", "zone-outage")}

	for _, status := range []types.ExperimentStatus{types.ExperimentStatusPending, types.ExperimentStatusInitiating,
		types.ExperimentStatusRunning, types.ExperimentStatusStopping} {
		account := &fake{templates: templates, experiments: []types.ExperimentSummary{
			experiment("EXPbusy", "demo", "half-the-nodes", status, time.Minute)}}
		err := (&Manager{client: account}).Create(options("demo", "zone-outage"))
		if err == nil || !strings.Contains(err.Error(), "eksdemo delete fis-experiment EXPbusy -c demo") || len(account.started) != 0 {
			t.Errorf("an experiment that is %s: %v, started %v", status, err, account.started)
		}
	}

	account := &fake{templates: templates, experiments: []types.ExperimentSummary{
		experiment("EXPother", "other", "zone-outage", types.ExperimentStatusRunning, time.Minute),
		experiment("EXPdone", "demo", "zone-outage", types.ExperimentStatusCompleted, time.Hour),
		experiment("EXPstopped", "demo", "zone-outage", types.ExperimentStatusStopped, time.Hour),
		experiment("EXPfailed", "demo", "zone-outage", types.ExperimentStatusFailed, time.Hour),
	}}
	if err := (&Manager{client: account}).Create(options("demo", "zone-outage")); err != nil || len(account.started) != 1 {
		t.Errorf("experiments of another cluster and ended ones do not block: %v, started %v", err, account.started)
	}
}

func TestADryRunStartsNothing(t *testing.T) {
	account := &fake{templates: []types.ExperimentTemplateSummary{template("EXTzone", "demo", "zone-outage")}}
	m := &Manager{client: account}
	m.SetDryRun()

	if err := m.Create(options("demo", "zone-outage")); err != nil || len(account.started) != 0 {
		t.Errorf("a dry run: %v, started %v", err, account.started)
	}
	// It still says that a name does not exist: a dry run that passes for a typo proves nothing.
	if err := m.Create(options("demo", "nope")); err == nil {
		t.Error("a dry run of a name that does not exist passed")
	}
}

// A stop takes only an id. The experiment of another cluster, or of somebody else in the account, is not stopped.
func TestDeleteStopsOnlyAnExperimentOfTheCluster(t *testing.T) {
	account := &fake{experiments: []types.ExperimentSummary{
		experiment("EXPmine", "demo", "zone-outage", types.ExperimentStatusRunning, time.Minute),
		experiment("EXPother", "other", "zone-outage", types.ExperimentStatusRunning, time.Minute),
		experiment("EXPdone", "demo", "zone-outage", types.ExperimentStatusCompleted, time.Hour),
		{Id: awssdk.String("EXPsomebody"), State: &types.ExperimentState{Status: types.ExperimentStatusRunning}},
	}}
	m := &Manager{client: account}

	if err := m.Delete(options("demo", "EXPmine")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"EXPother", "EXPsomebody"} {
		if err := m.Delete(options("demo", id)); err == nil || !strings.Contains(err.Error(), "not one of cluster") {
			t.Errorf("%s: %v", id, err)
		}
	}
	// One that has ended is not an error, and nothing is sent.
	if err := m.Delete(options("demo", "EXPdone")); err != nil {
		t.Errorf("an experiment that has ended: %v", err)
	}
	if err := m.Delete(options("demo", "EXPnope")); err == nil {
		t.Error("an id that does not exist passed")
	}
	if len(account.stopped) != 1 || account.stopped[0] != "EXPmine" {
		t.Errorf("stopped %v, want only the running experiment of the cluster", account.stopped)
	}
}

func TestGetListsTheExperimentsOfTheClusterNewestFirst(t *testing.T) {
	g := &Getter{client: &fake{experiments: []types.ExperimentSummary{
		experiment("EXPold", "demo", "zone-outage", types.ExperimentStatusCompleted, 2*time.Hour),
		experiment("EXPother", "other", "zone-outage", types.ExperimentStatusRunning, time.Minute),
		experiment("EXPnew", "demo", "half-the-nodes", types.ExperimentStatusRunning, time.Minute),
	}}}

	got, err := g.experiments("demo", "")
	if err != nil || len(got) != 2 || awssdk.ToString(got[0].Id) != "EXPnew" || awssdk.ToString(got[1].Id) != "EXPold" {
		t.Errorf("the experiments of the cluster: %v, %v", got, err)
	}
	if got, err := g.experiments("demo", "EXPold"); err != nil || len(got) != 1 {
		t.Errorf("one experiment by its id: %v, %v", got, err)
	}
	// The id of an experiment of another cluster is not found on this one.
	if _, err := g.experiments("demo", "EXPother"); !errors.As(err, new(resource.NotFoundError)) {
		t.Errorf("an experiment of another cluster: %v", err)
	}
	if got, err := g.experiments("empty", ""); err != nil || len(got) != 0 {
		t.Errorf("a cluster with no experiment is an empty list, not an error: %v, %v", got, err)
	}
}

// An uninstall deletes the role that an experiment acts with, so it stops what is running on the cluster and
// waits until it has ended. The experiment of another cluster is not its business.
func TestStopRunningWaitsUntilTheExperimentsHaveEnded(t *testing.T) {
	account := &fake{experiments: []types.ExperimentSummary{
		experiment("EXPmine", "demo", "zone-outage", types.ExperimentStatusRunning, time.Minute),
		experiment("EXPdone", "demo", "half-the-nodes", types.ExperimentStatusCompleted, time.Hour),
		experiment("EXPother", "other", "zone-outage", types.ExperimentStatusRunning, time.Minute),
	}}

	// FIS takes a while to undo an action: the experiment is stopping for two looks, and then it is stopped.
	looks := 0
	sleep := func(time.Duration) {
		looks++
		account.experiments[0].State.Status = types.ExperimentStatusStopping
		if looks == 3 {
			account.experiments[0].State.Status = types.ExperimentStatusStopped
		}
	}

	if err := stopRunning(account, "demo", time.Minute, time.Second, sleep); err != nil {
		t.Fatal(err)
	}
	if len(account.stopped) != 1 || account.stopped[0] != "EXPmine" {
		t.Errorf("stopped %v, want only the running experiment of the cluster", account.stopped)
	}
	if looks != 3 {
		t.Errorf("it looked %d times, want 3: it must not return while the experiment is stopping", looks)
	}
}

func TestStopRunningGivesUpAfterTheTimeout(t *testing.T) {
	account := &fake{experiments: []types.ExperimentSummary{
		experiment("EXPstuck", "demo", "zone-outage", types.ExperimentStatusRunning, time.Minute),
	}}
	looks := 0

	err := stopRunning(account, "demo", 3*time.Second, time.Second, func(time.Duration) { looks++ })
	if err == nil || !strings.Contains(err.Error(), "EXPstuck") || !strings.Contains(err.Error(), "eksdemo get fis-experiment -c demo") {
		t.Errorf("an experiment that does not end: %v", err)
	}
	if looks != 3 {
		t.Errorf("it looked %d times in 3 seconds at one a second", looks)
	}
}

func TestStopRunningWithNothingRunning(t *testing.T) {
	account := &fake{experiments: []types.ExperimentSummary{
		experiment("EXPdone", "demo", "zone-outage", types.ExperimentStatusStopped, time.Hour),
	}}

	err := stopRunning(account, "demo", time.Minute, time.Second, func(time.Duration) { t.Error("it waited for nothing") })
	if err != nil || len(account.stopped) != 0 {
		t.Errorf("%v, stopped %v", err, account.stopped)
	}

	account.listErr = errors.New("AccessDeniedException")
	if err := stopRunning(account, "demo", time.Minute, time.Second, func(time.Duration) {}); err == nil {
		t.Error("a list that fails is not a cluster with nothing running")
	}
}

// A stop that AWS refuses ends the uninstall there: to go on would delete the role under an experiment that runs.
func TestStopRunningDoesNotGoOnWhenAStopFails(t *testing.T) {
	account := &fake{stopErr: errors.New("AccessDeniedException"), experiments: []types.ExperimentSummary{
		experiment("EXPmine", "demo", "zone-outage", types.ExperimentStatusRunning, time.Minute),
	}}

	err := stopRunning(account, "demo", time.Minute, time.Second, func(time.Duration) { t.Error("it waited after a stop that failed") })
	if err == nil || !strings.Contains(err.Error(), "EXPmine") || !strings.Contains(err.Error(), "AccessDenied") {
		t.Errorf("a stop that fails: %v", err)
	}
}

// The list fails while the uninstall waits. That is not an experiment that has ended, so the uninstall stops there.
func TestStopRunningDoesNotTakeALookThatFailedForTheEnd(t *testing.T) {
	account := &fake{experiments: []types.ExperimentSummary{
		experiment("EXPmine", "demo", "zone-outage", types.ExperimentStatusRunning, time.Minute),
	}}

	err := stopRunning(account, "demo", time.Minute, time.Second, func(time.Duration) {
		account.listErr = errors.New("ThrottlingException")
	})
	if err == nil || !strings.Contains(err.Error(), "Throttling") {
		t.Errorf("a list that fails during the wait: %v", err)
	}
}
