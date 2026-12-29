package store

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Task is a single-level item in today's pomodoro queue.
type Task struct {
	ID                 string     `json:"id"`
	Title              string     `json:"title"`
	EstimatedPomodoros int        `json:"estimatedPomodoros"`
	CompletedPomodoros int        `json:"completedPomodoros"`
	Tag                string     `json:"tag,omitempty"`
	Done               bool       `json:"done"`
	CreatedAt          time.Time  `json:"createdAt"`
	CompletedAt        *time.Time `json:"completedAt,omitempty"`
}

// TaskQueue is the persisted today's task list plus optional active task.
type TaskQueue struct {
	ActiveTaskID string `json:"activeTaskId,omitempty"`
	Tasks        []Task `json:"tasks"`
}

// TaskInput is the payload for adding a new task.
type TaskInput struct {
	Title              string `json:"title"`
	EstimatedPomodoros int    `json:"estimatedPomodoros"`
	Tag                string `json:"tag,omitempty"`
}

// TaskPatch is a partial update for an existing task.
type TaskPatch struct {
	Title              *string `json:"title,omitempty"`
	EstimatedPomodoros *int    `json:"estimatedPomodoros,omitempty"`
	Tag                *string `json:"tag,omitempty"`
}

// NormalizeTaskTitle flattens whitespace like NormalizeNote and clamps to maxTaskTitleLength runes.
func NormalizeTaskTitle(raw string) string {
	return clampRunes(strings.Join(strings.Fields(raw), " "), maxTaskTitleLength)
}

func clampEstimatedPomodoros(n int) int {
	if n <= 0 {
		return 1
	}
	return min(n, 20)
}

func findTaskIndex(tasks []Task, id string, activeOnly bool) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(tasks, func(t Task) bool {
		return t.ID == id && (!activeOnly || !t.Done)
	})
}

func cloneTask(t Task) Task {
	if t.CompletedAt != nil {
		ts := *t.CompletedAt
		t.CompletedAt = &ts
	}
	return t
}

func cloneTaskQueue(q TaskQueue) TaskQueue {
	out := TaskQueue{
		ActiveTaskID: q.ActiveTaskID,
		Tasks:        make([]Task, len(q.Tasks)),
	}
	for i := range q.Tasks {
		out.Tasks[i] = cloneTask(q.Tasks[i])
	}
	return out
}

func uniqueTaskID(id string, seen map[string]struct{}, fallback int) string {
	id = strings.TrimSpace(id)
	if id == "" {
		id = fmt.Sprintf("task-%d", fallback)
	}
	if _, dup := seen[id]; !dup {
		return id
	}
	for n := 1; ; n++ {
		candidate := fmt.Sprintf("%s-%d", id, n)
		if _, dup := seen[candidate]; !dup {
			return candidate
		}
	}
}

func normalizeTaskQueue(q TaskQueue) TaskQueue {
	if q.Tasks == nil {
		q.Tasks = []Task{}
	}
	seen := make(map[string]struct{}, len(q.Tasks))
	out := make([]Task, 0, len(q.Tasks))
	for i, t := range q.Tasks {
		t.Title = NormalizeTaskTitle(t.Title)
		if t.Title == "" {
			continue
		}
		t.ID = uniqueTaskID(t.ID, seen, i+1)
		seen[t.ID] = struct{}{}
		t.EstimatedPomodoros = clampEstimatedPomodoros(t.EstimatedPomodoros)
		if t.CompletedPomodoros < 0 {
			t.CompletedPomodoros = 0
		}
		t.Tag = NormalizeTag(t.Tag)
		if !t.Done {
			t.CompletedAt = nil
		}
		out = append(out, t)
		if len(out) >= maxTaskCount {
			break
		}
	}
	q.Tasks = out

	if findTaskIndex(q.Tasks, q.ActiveTaskID, true) < 0 {
		q.ActiveTaskID = ""
	}
	return q
}

func emptyTaskQueue() TaskQueue { return TaskQueue{Tasks: []Task{}} }

func (s *Store) LoadTasks() (TaskQueue, error) {
	return loadCached(s, &s.tasksLoaded, &s.tasks, cloneTaskQueue, s.loadTasksLocked)
}

// LoadTasksReadOnly returns the cached TaskQueue without cloning Tasks.
// Callers must not mutate the returned slice.
func (s *Store) LoadTasksReadOnly() (TaskQueue, error) {
	return loadCached(s, &s.tasksLoaded, &s.tasks, nil, s.loadTasksLocked)
}

func (s *Store) loadTasksLocked() (TaskQueue, error) {
	if s.tasksLoaded {
		return s.tasks, nil
	}
	q, err := readJSONFile(filepath.Join(s.dir, tasksFileName), "tasks", emptyTaskQueue(), true, normalizeTaskQueue)
	if err != nil {
		return q, err
	}
	s.tasks, s.tasksLoaded = q, true
	return s.tasks, nil
}

func (s *Store) saveTasksLocked(q TaskQueue) {
	q = normalizeTaskQueue(q)
	s.tasks, s.tasksLoaded = cloneTaskQueue(q), true
	s.markDirtyLocked(persistTasks)
}

// SaveTasks updates the task queue in memory and schedules an atomic write to tasks.json.
func (s *Store) SaveTasks(q TaskQueue) error {
	s.mu.Lock()
	s.saveTasksLocked(q)
	s.mu.Unlock()
	s.schedulePersist()
	return nil
}

// AddTask appends a normalized task and schedules an atomic write to tasks.json.
func (s *Store) AddTask(input TaskInput, now time.Time) (Task, TaskQueue, error) {
	title := NormalizeTaskTitle(input.Title)
	if title == "" {
		return Task{}, TaskQueue{}, fmt.Errorf("store: task title is empty")
	}

	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return Task{}, TaskQueue{}, err
	}
	if len(q.Tasks) >= maxTaskCount {
		out := cloneTaskQueue(q)
		s.mu.Unlock()
		return Task{}, out, fmt.Errorf("store: task queue is full")
	}
	task := Task{
		ID:                 fmt.Sprintf("task-%d-%d", now.UnixNano(), len(q.Tasks)+1),
		Title:              title,
		EstimatedPomodoros: clampEstimatedPomodoros(input.EstimatedPomodoros),
		Tag:                NormalizeTag(input.Tag),
		CreatedAt:          now,
	}
	updated := cloneTaskQueue(q)
	updated.Tasks = append(updated.Tasks, task)
	s.saveTasksLocked(updated)
	outTask := cloneTask(task)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return outTask, outQueue, nil
}

// UpdateTask patches title/estimate/tag of an existing task.
func (s *Store) UpdateTask(id string, patch TaskPatch) (bool, TaskQueue, error) {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return false, TaskQueue{}, err
	}
	idx := findTaskIndex(q.Tasks, id, false)
	if idx < 0 {
		out := cloneTaskQueue(q)
		s.mu.Unlock()
		return false, out, nil
	}

	updated := cloneTaskQueue(q)
	t := updated.Tasks[idx]
	if patch.Title != nil {
		title := NormalizeTaskTitle(*patch.Title)
		if title == "" {
			out := cloneTaskQueue(q)
			s.mu.Unlock()
			return false, out, fmt.Errorf("store: task title is empty")
		}
		t.Title = title
	}
	if patch.EstimatedPomodoros != nil {
		t.EstimatedPomodoros = clampEstimatedPomodoros(*patch.EstimatedPomodoros)
	}
	if patch.Tag != nil {
		t.Tag = NormalizeTag(*patch.Tag)
	}
	updated.Tasks[idx] = t
	s.saveTasksLocked(updated)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return true, outQueue, nil
}

// ToggleTaskDone flips Done, sets/clears CompletedAt, and clears ActiveTaskID when the active task is completed.
func (s *Store) ToggleTaskDone(id string, now time.Time) (task Task, found bool, becameDone bool, q TaskQueue, err error) {
	s.mu.Lock()
	loaded, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return Task{}, false, false, TaskQueue{}, err
	}
	idx := findTaskIndex(loaded.Tasks, id, false)
	if idx < 0 {
		out := cloneTaskQueue(loaded)
		s.mu.Unlock()
		return Task{}, false, false, out, nil
	}

	updated := cloneTaskQueue(loaded)
	t := updated.Tasks[idx]
	t.Done = !t.Done
	if t.Done {
		ts := now
		t.CompletedAt = &ts
		becameDone = true
		if updated.ActiveTaskID == t.ID {
			updated.ActiveTaskID = ""
		}
	} else {
		t.CompletedAt = nil
	}
	updated.Tasks[idx] = t
	s.saveTasksLocked(updated)
	outTask := cloneTask(t)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return outTask, true, becameDone, outQueue, nil
}

// DeleteTask removes a task by ID and clears ActiveTaskID if it matched.
func (s *Store) DeleteTask(id string) (bool, TaskQueue, error) {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return false, TaskQueue{}, err
	}
	idx := findTaskIndex(q.Tasks, id, false)
	if idx < 0 {
		out := cloneTaskQueue(q)
		s.mu.Unlock()
		return false, out, nil
	}

	updated := cloneTaskQueue(q)
	updated.Tasks = append(updated.Tasks[:idx], updated.Tasks[idx+1:]...)
	if updated.ActiveTaskID == id {
		updated.ActiveTaskID = ""
	}
	s.saveTasksLocked(updated)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return true, outQueue, nil
}

// ReorderTasks reorders by ids, keeping remaining tasks in original relative order at the end.
func (s *Store) ReorderTasks(ids []string) (TaskQueue, error) {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return TaskQueue{}, err
	}
	byID := make(map[string]Task, len(q.Tasks))
	for _, t := range q.Tasks {
		byID[t.ID] = t
	}
	ordered := make([]Task, 0, len(q.Tasks))
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		t, ok := byID[id]
		if !ok {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, t)
	}
	for _, t := range q.Tasks {
		if _, used := seen[t.ID]; used {
			continue
		}
		ordered = append(ordered, t)
	}
	q.Tasks = ordered
	s.saveTasksLocked(q)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return outQueue, nil
}

// ClearCompletedTasks removes all Done tasks and returns the removed count.
func (s *Store) ClearCompletedTasks() (int, TaskQueue, error) {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return 0, TaskQueue{}, err
	}
	kept := make([]Task, 0, len(q.Tasks))
	removed := 0
	for _, t := range q.Tasks {
		if t.Done {
			removed++
			continue
		}
		kept = append(kept, t)
	}
	q.Tasks = kept
	s.saveTasksLocked(q)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return removed, outQueue, nil
}

// SelectActiveTask sets ActiveTaskID when the task exists and is not done; empty id clears it.
func (s *Store) SelectActiveTask(id string) (TaskQueue, error) {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return TaskQueue{}, err
	}
	if id == "" {
		q.ActiveTaskID = ""
	} else if findTaskIndex(q.Tasks, id, true) >= 0 {
		q.ActiveTaskID = id
	}
	s.saveTasksLocked(q)
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return outQueue, nil
}

// ActiveTask returns a copy of the currently active non-done task, or nil.
func (s *Store) ActiveTask() (*Task, error) {
	q, err := s.LoadTasks()
	if err != nil {
		return nil, err
	}
	if idx := findTaskIndex(q.Tasks, q.ActiveTaskID, true); idx >= 0 {
		t := cloneTask(q.Tasks[idx])
		return &t, nil
	}
	return nil, nil
}

// IncrementActiveTaskPomodoro increments CompletedPomodoros of the active non-done task by 1.
func (s *Store) IncrementActiveTaskPomodoro() (*Task, TaskQueue, error) {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return nil, TaskQueue{}, err
	}
	idx := findTaskIndex(q.Tasks, q.ActiveTaskID, true)
	if idx < 0 {
		out := cloneTaskQueue(q)
		s.mu.Unlock()
		return nil, out, nil
	}
	updated := cloneTaskQueue(q)
	updated.Tasks[idx].CompletedPomodoros++
	s.saveTasksLocked(updated)
	t := cloneTask(s.tasks.Tasks[idx])
	outQueue := cloneTaskQueue(s.tasks)
	s.mu.Unlock()

	s.schedulePersist()
	return &t, outQueue, nil
}

// DecrementActiveTaskPomodoro reverses one completed pomodoro on the active task.
func (s *Store) DecrementActiveTaskPomodoro() error {
	s.mu.Lock()
	q, err := s.loadTasksLocked()
	if err != nil {
		s.mu.Unlock()
		return err
	}
	idx := findTaskIndex(q.Tasks, q.ActiveTaskID, true)
	if idx < 0 || q.Tasks[idx].CompletedPomodoros <= 0 {
		s.mu.Unlock()
		return nil
	}
	updated := cloneTaskQueue(q)
	updated.Tasks[idx].CompletedPomodoros--
	s.saveTasksLocked(updated)
	s.mu.Unlock()

	s.schedulePersist()
	return nil
}

func (s *Store) restoreTasksLocked(bundle *TaskQueue, mode string) (TaskQueue, error) {
	if bundle == nil {
		existing, err := s.loadTasksLocked()
		if err != nil {
			return TaskQueue{}, err
		}
		return existing, nil
	}

	incoming := normalizeTaskQueue(*bundle)
	if mode == "replace" {
		s.saveTasksLocked(incoming)
		return s.tasks, nil
	}

	existing, err := s.loadTasksLocked()
	if err != nil {
		return TaskQueue{}, err
	}
	merged := cloneTaskQueue(existing)
	seen := make(map[string]struct{}, len(merged.Tasks)+len(incoming.Tasks))
	for _, t := range merged.Tasks {
		seen[t.ID] = struct{}{}
	}
	for _, t := range incoming.Tasks {
		if len(merged.Tasks) >= maxTaskCount {
			break
		}
		if _, dup := seen[t.ID]; dup {
			continue
		}
		seen[t.ID] = struct{}{}
		merged.Tasks = append(merged.Tasks, t)
	}
	if existing.ActiveTaskID == "" && findTaskIndex(merged.Tasks, incoming.ActiveTaskID, true) >= 0 {
		merged.ActiveTaskID = incoming.ActiveTaskID
	}
	s.saveTasksLocked(merged)
	return s.tasks, nil
}
