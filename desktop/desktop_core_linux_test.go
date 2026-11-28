package main

import (
	"encoding/json"
	"net"
	"net/rpc"
	"testing"
	"time"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/db"
	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

func TestDesktopWindowCallsShareCoreState(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	app := NewApp(store, nil)
	core := &desktopCore{app: app, methods: desktopMethods(app)}
	server := rpc.NewServer()
	if err := server.RegisterName("Core", core); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		serverConn, clientConn := net.Pipe()
		go server.ServeConn(serverConn)
		client := rpc.NewClient(clientConn)
		t.Cleanup(func() { _ = client.Close() })

		today := time.Now().Format("2006-01-02")
		if i == 0 {
			create := DesktopCall{Method: "SaveRoutineGoal", Args: []json.RawMessage{
				json.RawMessage(`{"kind":"task","title":"Review physics","weekdays":127,"startDate":"` + today + `"}`),
				json.RawMessage(`""`),
			}}
			var result json.RawMessage
			if err := client.Call("Core.Call", create, &result); err != nil {
				t.Fatal(err)
			}
		}

		var result json.RawMessage
		request := DesktopCall{Method: "GetRoutineDay", Args: []json.RawMessage{json.RawMessage(`"` + today + `"`)}}
		if err := client.Call("Core.Call", request, &result); err != nil {
			t.Fatal(err)
		}
		var day model.RoutineDay
		if err := json.Unmarshal(result, &day); err != nil {
			t.Fatal(err)
		}
		if len(day.Items) != 1 || day.Items[0].Title != "Review physics" {
			t.Fatalf("unexpected routines after window connection %d: %+v", i+1, day.Items)
		}
		if err := client.Call("Core.Call", DesktopCall{Method: "QuitApp"}, &result); err == nil {
			t.Fatal("window can invoke an unlisted method")
		}
		if err := client.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
