package consultant_test

import (
	"net/http"
	"testing"

	"github.com/hashicorp/consul/api"
	"github.com/hashicorp/consul/api/watch"
	"github.com/myENA/consultant/v2"
)

func TestWatch(t *testing.T) {
	t.Run("package-funcs", func(t *testing.T) {
		errs := make(map[string]error)
		_, errs["key"] = consultant.WatchKey("key", true, "", "")
		_, errs["keyprefix"] = consultant.WatchKeyPrefix("keyprefix", true, "", "")
		_, errs["nodes"] = consultant.WatchNodes(true, "", "")
		_, errs["services-stale"] = consultant.WatchServices(true, "", "")
		_, errs["service-tag-stale"] = consultant.WatchService("service", "tag", true, true, "", "")
		_, errs["checks-service"] = consultant.WatchChecks("service", "", true, "", "")
		_, errs["checks-state"] = consultant.WatchChecks("", "pass", true, "", "")
		_, errs["event"] = consultant.WatchEvent("event", "", "")
		_, errs["connect-roots"] = consultant.WatchConnectRoots("", "")
		_, errs["connect-leaf"] = consultant.WatchConnectLeaf("service", "", "")
		_, errs["agent-service"] = consultant.WatchAgentService("sid")

		for n, err := range errs {
			if err != nil {
				t.Logf("error creating plan %q: %s", n, err)
				t.Fail()
			}
		}
	})
}

func TestWatchClientKey(t *testing.T) {
	t.Setenv(api.HTTPTokenFileEnvName, "")
	client, err := consultant.NewClient(&api.Config{
		Address:    "127.0.0.1:8500",
		Scheme:     "http",
		Datacenter: "example-dc",
		Token:      "example-token",
		HttpClient: &http.Client{},
	})
	if err != nil {
		t.Fatal(err)
	}

	var gotIndex uint64
	var gotValue any
	handler := func(index uint64, value any) {
		gotIndex, gotValue = index, value
	}

	plan, err := client.WatchKey("config/web", true, handler)
	if err != nil || plan == nil {
		t.Fatalf("WatchKey() = %+v, %v; want a watch plan", plan, err)
	}
	if plan.Type != "key" || plan.Datacenter != "example-dc" || plan.Token != "example-token" {
		t.Fatalf("WatchKey() plan type = %q, datacenter = %q, token = %q", plan.Type, plan.Datacenter, plan.Token)
	}
	if plan.Handler == nil || plan.HybridHandler != nil {
		t.Fatal("WatchKey() should configure only the index handler")
	}
	pair := &api.KVPair{Key: "config/web"}
	plan.Handler(42, pair)
	if gotIndex != 42 || gotValue != pair {
		t.Fatalf("handler received %d, %v; want index 42 and the KV pair", gotIndex, gotValue)
	}

	if plan, err := client.WatchKey("", true, handler); err == nil || plan != nil {
		t.Fatalf("WatchKey() with empty key = %+v, %v; want a nil plan and error", plan, err)
	}
}

func TestWatchAgentServiceHybridHandler(t *testing.T) {
	var gotParam watch.BlockingParamVal
	var gotValue any
	plan, err := consultant.WatchAgentServiceHybridHandler("web-1", func(param watch.BlockingParamVal, value any) {
		gotParam, gotValue = param, value
	})
	if err != nil || plan == nil {
		t.Fatalf("WatchAgentServiceHybridHandler() = %+v, %v; want a watch plan", plan, err)
	}
	if plan.Type != "agent_service" || plan.Handler != nil || plan.HybridHandler == nil {
		t.Fatalf("want an agent_service watch with only a hybrid handler; got type %q", plan.Type)
	}
	hash := watch.WaitHashVal("content-hash")
	service := &api.AgentService{ID: "web-1"}
	plan.HybridHandler(hash, service)
	if gotParam != hash || gotValue != service {
		t.Fatalf("handler received %v, %v; want the hash and service", gotParam, gotValue)
	}
}
