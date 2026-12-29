package app

import (
	"testing"
	"time"

	"maidoro/internal/events"
	"maidoro/internal/store"
)

func TestToggleTaskDonePublishesTaskCompleted(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.Flush() })
	task, _, err := st.AddTask(store.TaskInput{Title: "写总线", EstimatedPomodoros: 1}, time.Now())
	if err != nil {
		t.Fatalf("AddTask: %v", err)
	}

	bus := events.NewBus()
	defer bus.Close()
	c := &Controller{store: st, settings: store.DefaultSettings(), bus: bus}

	ch, cancel := bus.Subscribe("test", events.TaskCompleted)
	defer cancel()

	if err := c.ToggleTaskDone(task.ID); err != nil {
		t.Fatalf("ToggleTaskDone: %v", err)
	}

	select {
	case ev := <-ch:
		if ev.Type != events.TaskCompleted || ev.Task == nil || ev.Task.ID != task.ID || !ev.Task.Done {
			t.Fatalf("unexpected event: %+v", ev)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for task.completed")
	}
}
