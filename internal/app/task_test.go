package app

import (
	"testing"
	"time"

	"maidoro/internal/store"
)

func TestOnRecordActiveTaskAssociation(t *testing.T) {
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatalf("store.New: %v", err)
	}
	t.Cleanup(func() { _ = st.Flush() })
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	task, _, err := st.AddTask(store.TaskInput{
		Title:              "写队列",
		EstimatedPomodoros: 3,
		Tag:                "编码",
	}, now)
	if err != nil {
		t.Fatalf("AddTask: %v", err)
	}
	if _, err := st.SelectActiveTask(task.ID); err != nil {
		t.Fatalf("SelectActiveTask: %v", err)
	}

	c := &Controller{store: st, settings: store.DefaultSettings()}

	c.onRecord(store.Record{
		StartedAt:     now.Add(-25 * time.Minute),
		EndedAt:       now,
		Phase:         store.PhaseFocus,
		ActualSeconds: 1500,
		Completed:     true,
		Tag:           "工作",
	})
	recs, err := st.LoadRecords()
	if err != nil || len(recs) != 1 {
		t.Fatalf("records after complete: %+v err=%v", recs, err)
	}
	if recs[0].Note != "写队列" || recs[0].Tag != "编码" {
		t.Fatalf("expected task title/tag on complete record, got note=%q tag=%q", recs[0].Note, recs[0].Tag)
	}
	q, err := st.LoadTasks()
	if err != nil || len(q.Tasks) != 1 || q.Tasks[0].CompletedPomodoros != 1 {
		t.Fatalf("expected completedPomodoros=1, got %+v err=%v", q, err)
	}

	c.onRecord(store.Record{
		StartedAt:     now.Add(5 * time.Minute),
		EndedAt:       now.Add(8 * time.Minute),
		Phase:         store.PhaseFocus,
		ActualSeconds: 180,
		Completed:     false,
		Note:          "细节",
		Tag:           "工作",
	})
	recs, err = st.LoadRecords()
	if err != nil || len(recs) != 2 {
		t.Fatalf("records after skip: %+v err=%v", recs, err)
	}
	skip := recs[1]
	if skip.Completed {
		t.Fatal("expected skipped record")
	}
	if skip.Note != "写队列 · 细节" || skip.Tag != "编码" {
		t.Fatalf("expected combined skip note/tag, got note=%q tag=%q", skip.Note, skip.Tag)
	}
	q, err = st.LoadTasks()
	if err != nil || q.Tasks[0].CompletedPomodoros != 1 {
		t.Fatalf("skip must not increment pomodoros: %+v err=%v", q, err)
	}

	c.onRecord(store.Record{
		StartedAt:     now.Add(10 * time.Minute),
		EndedAt:       now.Add(15 * time.Minute),
		Phase:         store.PhaseShortBreak,
		ActualSeconds: 300,
		Completed:     true,
		Note:          "休息",
		Tag:           "工作",
	})
	recs, err = st.LoadRecords()
	if err != nil || len(recs) != 3 {
		t.Fatalf("records after break: %+v err=%v", recs, err)
	}
	brk := recs[2]
	if brk.Note != "休息" || brk.Tag != "工作" {
		t.Fatalf("break must not attach task title/tag, got note=%q tag=%q", brk.Note, brk.Tag)
	}
	q, err = st.LoadTasks()
	if err != nil || q.Tasks[0].CompletedPomodoros != 1 {
		t.Fatalf("break must not increment pomodoros: %+v err=%v", q, err)
	}
}
