package server

import (
	"strconv"
	"testing"

	"github.com/Autumn-27/artex/db"
)

// A weekly plan bound to a finished task re-creates it once per occurrence.
func TestCalendarRepeatRecreatesFinishedTask(t *testing.T) {
	s, sc := manualScheduleTestServer(t)
	task := manualScheduleTask(t, s)
	oldID, _ := strconv.ParseInt(task.ID, 10, 64)
	plan, err := s.m.pg.CreateTaskSchedule(db.TaskScheduleInput{Name: "daily repeat", Enabled: true, ScheduleType: "weekly", TimezoneMode: "beijing", Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, StartTime: "00:00", TaskIDs: []int64{oldID}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.m.pg.DeleteTaskSchedule(plan.ID) })
	bound := func() []int64 {
		t.Helper()
		p, err := s.m.pg.GetTaskSchedule(plan.ID)
		if err != nil {
			t.Fatal(err)
		}
		return p.TaskIDs
	}
	count := func() int {
		t.Helper()
		var n int
		if err := s.m.pg.QueryRow(`SELECT COUNT(*) FROM tasks WHERE goal=$1 AND deleted_at IS NULL`, task.Goal).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()

	// First sight of the plan only records the occurrence.
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-19T10:00:00+08:00"))
	if ids := bound(); len(ids) != 1 || ids[0] != oldID || count() != before {
		t.Fatalf("first tick must not create tasks: bound=%v count=%d", ids, count())
	}
	if err := s.m.SetTaskStatus(task.ID, "done"); err != nil {
		t.Fatal(err)
	}
	// Finished, but still the same day: nothing happens.
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-19T20:00:00+08:00"))
	if ids := bound(); len(ids) != 1 || ids[0] != oldID || count() != before {
		t.Fatalf("same occurrence must not create tasks: bound=%v count=%d", ids, count())
	}
	// Next midnight: one fresh task replaces the finished one.
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-20T00:00:05+08:00"))
	ids := bound()
	if len(ids) != 1 || ids[0] == oldID || count() != before+1 {
		t.Fatalf("next occurrence must re-create the task: bound=%v count=%d want %d", ids, count(), before+1)
	}
	newID := ids[0]
	fresh, ok := s.m.Task(strconv.FormatInt(newID, 10))
	if !ok {
		t.Fatalf("new task #%d not loaded", newID)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(fresh.ID, DeleteTaskOptions{}) })
	if fresh.Goal != task.Goal || fresh.Description != task.Description {
		t.Fatalf("new task differs: %q / %q", fresh.Description, fresh.Goal)
	}
	// Later ticks of the same occurrence create nothing more.
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-20T00:00:10+08:00"))
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-20T15:00:00+08:00"))
	if got := bound(); len(got) != 1 || got[0] != newID || count() != before+1 {
		t.Fatalf("occurrence handled twice: bound=%v count=%d", got, count())
	}
	// A task still running at the next occurrence is left alone.
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-21T00:00:05+08:00"))
	if got := bound(); len(got) != 1 || got[0] != newID || count() != before+1 {
		t.Fatalf("running task must not be re-created: bound=%v count=%d", got, count())
	}
	hist, err := s.m.pg.ListScheduleHistory(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	repeats := 0
	for _, h := range hist {
		if h.Action == "repeat" && h.Success {
			repeats++
		}
	}
	if repeats != 1 {
		t.Fatalf("want one repeat history row, got %d", repeats)
	}
}

// A plan bound to an archived task repeats from the archive record; a bound
// task that is simply gone leaves a failed history row instead of silence.
func TestCalendarRepeatFromArchivedTask(t *testing.T) {
	s, sc := manualScheduleTestServer(t)
	archived := manualScheduleTask(t, s)
	gone := manualScheduleTask(t, s)
	archivedID, _ := strconv.ParseInt(archived.ID, 10, 64)
	goneID, _ := strconv.ParseInt(gone.ID, 10, 64)
	plan, err := s.m.pg.CreateTaskSchedule(db.TaskScheduleInput{Name: "archived repeat", Enabled: true, ScheduleType: "weekly", TimezoneMode: "beijing", Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, StartTime: "00:00", TaskIDs: []int64{archivedID, goneID}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.m.pg.DeleteTaskSchedule(plan.ID) })
	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-19T10:00:00+08:00"))

	// Archiving unloads the task and keeps its name, description and goal in
	// the archive record; the task row itself is blanked.
	goal := "archived goal " + archived.ID
	if _, err := s.m.pg.Exec(`INSERT INTO task_archives(task_id,state,phase,progress,error,warnings,format_version,task_name,task_description,task_goal,original_status,category_name_snapshot,source_task_ids,remaining_timeout_seconds,requested_at)
VALUES ($1,'ready','ready',100,'','[]',1,'archived repeat task','archived description',$2,'done','','{}',0,now())`, archivedID, goal); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = s.m.pg.Exec(`DELETE FROM task_archives WHERE task_id=$1`, archivedID) })
	s.m.mu.Lock()
	delete(s.m.tasks, archived.ID)
	delete(s.m.tasks, gone.ID)
	s.m.mu.Unlock()
	t.Cleanup(func() {
		s.m.mu.Lock()
		s.m.tasks[archived.ID] = archived
		s.m.tasks[gone.ID] = gone
		s.m.mu.Unlock()
	})

	sc.spawnRepeatTasksAt(calendarTestTime("2026-10-20T00:00:05+08:00"))
	p, err := s.m.pg.GetTaskSchedule(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	var fresh *Task
	keptGone := false
	for _, id := range p.TaskIDs {
		if id == archivedID {
			t.Fatalf("archived task still bound: %v", p.TaskIDs)
		}
		if id == goneID {
			keptGone = true
			continue
		}
		task, ok := s.m.Task(strconv.FormatInt(id, 10))
		if !ok {
			t.Fatalf("new task #%d not loaded", id)
		}
		fresh = task
	}
	if fresh == nil || !keptGone {
		t.Fatalf("want a new task beside the missing one, bound=%v", p.TaskIDs)
	}
	t.Cleanup(func() { _, _ = s.m.DeleteTask(fresh.ID, DeleteTaskOptions{}) })
	if fresh.Goal != goal || fresh.Description != "archived description" {
		t.Fatalf("new task differs: %q / %q", fresh.Description, fresh.Goal)
	}
	hist, err := s.m.pg.ListScheduleHistory(plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	ok, failed := 0, 0
	for _, h := range hist {
		if h.Action != "repeat" {
			continue
		}
		if h.Success {
			ok++
		} else {
			failed++
		}
	}
	if ok != 1 || failed != 1 {
		t.Fatalf("want one repeat and one failed repeat row, got %d / %d", ok, failed)
	}
}
