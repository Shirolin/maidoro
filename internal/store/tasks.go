package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	s := strings.Join(strings.Fields(raw), " ")
	if s == "" {
		return ""
	}
	if runes := []rune(s); len(runes) > maxTaskTitleLength {
		s = strings.TrimSpace(string(runes[:maxTaskTitleLength]))
	}
	return s
}

func clampEstimatedPomodoros(n int) int {
	if n <= 0 {
		return 1
	}
	if n > 20 {
		return 20
	}
	return n
}

func newTaskID(now time.Time, n int) string {
	return fmt.Sprintf("task-%d-%d", now.UnixNano(), n)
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

	activeOK := false
	if q.ActiveTaskID != "" {
		for i := range q.Tasks {
			if q.Tasks[i].ID == q.ActiveTaskID && !q.Tasks[i].Done {
				activeOK = true
				break
			}
		}
	}
	if !activeOK {
		q.ActiveTaskID = ""
	}
	return q
}

func emptyTaskQueue() TaskQueue {
	return TaskQueue{Tasks: []Task{}}
}

func (s *Store) LoadTasks() (TaskQueue, error) {
	s.mu.RLock()
	if s.tasksLoaded {
		q := cloneTaskQueue(s.tasks)
		s.mu.RUnlock()
		return q, nil
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	q, err := s.loadTasksLocked()
	if err != nil {
		return q, err
	}
	return cloneTaskQueue(q), nil
}

func (s *Store) loadTasksLocked() (TaskQueue, error) {
	if s.tasksLoaded {
		return s.tasks, nil
	}
	q := emptyTaskQueue()
	data, err := os.ReadFile(filepath.Join(s.dir, tasksFileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.tasks, s.tasksLoaded = q, true
			return q, nil
		}
		return q, fmt.Errorf("store: read tasks: %w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		s.tasks, s.tasksLoaded = q, true
		return q, nil
	}
	if err := json.Unmarshal(data, &q); err != nil {
		return emptyTaskQueue(), fmt.Errorf("store: parse tasks: %w", err)
	}
	s.tasks, s.tasksLoaded = normalizeTaskQueue(q), true
	return s.tasks, nil
}

func (s *Store) saveTasksLocked(q TaskQueue) error {
	q = normalizeTaskQueue(q)
	if err := writeJSONAtomic(filepath.Join(s.dir, tasksFileName), q); err != nil {
		return err
	}
	s.tasks, s.tasksLoaded = cloneTaskQueue(q), true
	return nil
}

// SaveTasks atomically writes tasks.json.
func (s *Store) SaveTasks(q TaskQueue) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.saveTasksLocked(q)
}

// AddTask appends a normalized task and atomically saves the queue.
func (s *Store) AddTask(input TaskInput, now time.Time) (Task, TaskQueue, error) {
	title := NormalizeTaskTitle(input.Title)
	if title == "" {
		return Task{}, TaskQueue{}, fmt.Errorf("store: task title is empty")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
		return Task{}, TaskQueue{}, err
	}
	if len(q.Tasks) >= maxTaskCount {
		return Task{}, cloneTaskQueue(q), fmt.Errorf("store: task queue is full")
	}
	task := Task{
		ID:                 newTaskID(now, len(q.Tasks)+1),
		Title:              title,
		EstimatedPomodoros: clampEstimatedPomodoros(input.EstimatedPomodoros),
		Tag:                NormalizeTag(input.Tag),
		CreatedAt:          now,
	}
	updated := cloneTaskQueue(q)
	updated.Tasks = append(updated.Tasks, task)
	if err := s.saveTasksLocked(updated); err != nil {
		return Task{}, TaskQueue{}, err
	}
	return cloneTask(task), cloneTaskQueue(s.tasks), nil
}

// UpdateTask patches title/estimate/tag of an existing task.
func (s *Store) UpdateTask(id string, patch TaskPatch) (bool, TaskQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
		return false, TaskQueue{}, err
	}
	idx := -1
	for i := range q.Tasks {
		if q.Tasks[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, cloneTaskQueue(q), nil
	}

	updated := cloneTaskQueue(q)
	t := updated.Tasks[idx]
	if patch.Title != nil {
		title := NormalizeTaskTitle(*patch.Title)
		if title == "" {
			return false, cloneTaskQueue(q), fmt.Errorf("store: task title is empty")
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
	if err := s.saveTasksLocked(updated); err != nil {
		return false, TaskQueue{}, err
	}
	return true, cloneTaskQueue(s.tasks), nil
}

// ToggleTaskDone flips Done, sets/clears CompletedAt, and clears ActiveTaskID when the active task is completed.
func (s *Store) ToggleTaskDone(id string, now time.Time) (task Task, found bool, becameDone bool, q TaskQueue, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	loaded, err := s.loadTasksLocked()
	if err != nil {
		return Task{}, false, false, TaskQueue{}, err
	}
	idx := -1
	for i := range loaded.Tasks {
		if loaded.Tasks[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Task{}, false, false, cloneTaskQueue(loaded), nil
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
	if err := s.saveTasksLocked(updated); err != nil {
		return Task{}, false, false, TaskQueue{}, err
	}
	return cloneTask(t), true, becameDone, cloneTaskQueue(s.tasks), nil
}

// DeleteTask removes a task by ID and clears ActiveTaskID if it matched.
func (s *Store) DeleteTask(id string) (bool, TaskQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
		return false, TaskQueue{}, err
	}
	idx := -1
	for i := range q.Tasks {
		if q.Tasks[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false, cloneTaskQueue(q), nil
	}

	updated := cloneTaskQueue(q)
	updated.Tasks = append(updated.Tasks[:idx], updated.Tasks[idx+1:]...)
	if updated.ActiveTaskID == id {
		updated.ActiveTaskID = ""
	}
	if err := s.saveTasksLocked(updated); err != nil {
		return false, TaskQueue{}, err
	}
	return true, cloneTaskQueue(s.tasks), nil
}

// ReorderTasks reorders by ids, keeping remaining tasks in original relative order at the end.
func (s *Store) ReorderTasks(ids []string) (TaskQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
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
	if err := s.saveTasksLocked(q); err != nil {
		return TaskQueue{}, err
	}
	return cloneTaskQueue(s.tasks), nil
}

// ClearCompletedTasks removes all Done tasks and returns the removed count.
func (s *Store) ClearCompletedTasks() (int, TaskQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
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
	if err := s.saveTasksLocked(q); err != nil {
		return 0, TaskQueue{}, err
	}
	return removed, cloneTaskQueue(s.tasks), nil
}

// SelectActiveTask sets ActiveTaskID when the task exists and is not done; empty id clears it.
func (s *Store) SelectActiveTask(id string) (TaskQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
		return TaskQueue{}, err
	}
	if id == "" {
		q.ActiveTaskID = ""
	} else {
		found := false
		for i := range q.Tasks {
			if q.Tasks[i].ID == id && !q.Tasks[i].Done {
				found = true
				break
			}
		}
		if found {
			q.ActiveTaskID = id
		}
	}
	if err := s.saveTasksLocked(q); err != nil {
		return TaskQueue{}, err
	}
	return cloneTaskQueue(s.tasks), nil
}

// ActiveTask returns a copy of the currently active non-done task, or nil.
func (s *Store) ActiveTask() (*Task, error) {
	q, err := s.LoadTasks()
	if err != nil {
		return nil, err
	}
	if q.ActiveTaskID == "" {
		return nil, nil
	}
	for i := range q.Tasks {
		if q.Tasks[i].ID == q.ActiveTaskID && !q.Tasks[i].Done {
			t := cloneTask(q.Tasks[i])
			return &t, nil
		}
	}
	return nil, nil
}

// IncrementActiveTaskPomodoro increments CompletedPomodoros of the active non-done task by 1.
func (s *Store) IncrementActiveTaskPomodoro() (*Task, TaskQueue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
		return nil, TaskQueue{}, err
	}
	if q.ActiveTaskID == "" {
		return nil, cloneTaskQueue(q), nil
	}
	idx := -1
	for i := range q.Tasks {
		if q.Tasks[i].ID == q.ActiveTaskID && !q.Tasks[i].Done {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil, cloneTaskQueue(q), nil
	}
	updated := cloneTaskQueue(q)
	updated.Tasks[idx].CompletedPomodoros++
	if err := s.saveTasksLocked(updated); err != nil {
		return nil, TaskQueue{}, err
	}
	t := cloneTask(s.tasks.Tasks[idx])
	return &t, cloneTaskQueue(s.tasks), nil
}

// DecrementActiveTaskPomodoro reverses one completed pomodoro on the active task.
func (s *Store) DecrementActiveTaskPomodoro() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	q, err := s.loadTasksLocked()
	if err != nil {
		return err
	}
	if q.ActiveTaskID == "" {
		return nil
	}
	idx := -1
	for i := range q.Tasks {
		if q.Tasks[i].ID == q.ActiveTaskID && !q.Tasks[i].Done {
			idx = i
			break
		}
	}
	if idx < 0 || q.Tasks[idx].CompletedPomodoros <= 0 {
		return nil
	}
	updated := cloneTaskQueue(q)
	updated.Tasks[idx].CompletedPomodoros--
	return s.saveTasksLocked(updated)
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
		if err := s.saveTasksLocked(incoming); err != nil {
			return TaskQueue{}, err
		}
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
	if existing.ActiveTaskID == "" && incoming.ActiveTaskID != "" {
		for i := range merged.Tasks {
			if merged.Tasks[i].ID == incoming.ActiveTaskID && !merged.Tasks[i].Done {
				merged.ActiveTaskID = incoming.ActiveTaskID
				break
			}
		}
	}
	if err := s.saveTasksLocked(merged); err != nil {
		return TaskQueue{}, err
	}
	return s.tasks, nil
}
