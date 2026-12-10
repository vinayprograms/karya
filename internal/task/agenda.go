package task

import (
	"slices"
	"sort"
	"time"

	"github.com/vinayprograms/karya/internal/config"
)

// AgendaItem represents a single entry in the agenda view.
type AgendaItem struct {
	Task        *Task
	Date        time.Time
	HasTime     bool
	HasEnd      bool
	EndTime     time.Time
	IsOverdue   bool
	IsDeadline  bool
	DueWindow   bool
	Warning     bool
	ClockActive bool
	Schedule    *Schedule
	IsCompleted bool
	CompletedAt time.Time
	TargetState string
}

// AgendaDay groups agenda items appearing on a single date.
type AgendaDay struct {
	Date  time.Time
	Items []AgendaItem
}

// QueryAgenda loads all tasks and returns agenda items within [start, end],
// grouped by day. Only tasks with scheduled or due dates are included.
// When includeOverdue is true, past-due items appear on today's date.
func QueryAgenda(c *config.Config, start, end time.Time, includeOverdue bool) ([]AgendaDay, error) {
	tasks, err := ListTasks(c, "", true)
	if err != nil {
		return nil, err
	}

	today := truncateToDay(time.Now())
	startDay := truncateToDay(start)
	endDay := truncateToDay(end)

	// Collect agenda items grouped by day
	dayMap := make(map[time.Time][]AgendaItem)

	sort.SliceStable(tasks, func(left, right int) bool {
		if tasks[left].FilePath != tasks[right].FilePath {
			return tasks[left].FilePath < tasks[right].FilePath
		}
		return tasks[left].LineNum > tasks[right].LineNum
	})
	for index := 0; index < len(tasks); index++ {
		t := tasks[index]
		for _, field := range []string{"scheduled", "due"} {
			token := t.ScheduledAt
			if field == "due" {
				token = t.DueAt
			}
			if token == "" {
				continue
			}
			schedule, err := ParseSchedule(token)
			if err != nil || schedule.Rule == "" {
				continue
			}
			if err := schedule.anchor(t, field, time.Now(), true); err != nil {
				return nil, err
			}
		}
	}
	tasks, err = ListTasks(c, "", true)
	if err != nil {
		return nil, err
	}
	for _, t := range tasks {
		// Process scheduled date
		if t.ScheduledAt != "" {
			addAgendaEntries(c, t, t.ScheduledAt, false, startDay, endDay, today, includeOverdue, dayMap)
		}
		// Process deadline date
		if t.DueAt != "" {
			addAgendaEntries(c, t, t.DueAt, true, startDay, endDay, today, includeOverdue, dayMap)
		}
	}

	// Surface historical completions for recurring tasks
	coveredDays := make(map[*Task]map[time.Time]bool)
	for _, items := range dayMap {
		for _, item := range items {
			if item.Schedule != nil && item.Schedule.Recurrence != nil {
				if coveredDays[item.Task] == nil {
					coveredDays[item.Task] = make(map[time.Time]bool)
				}
				coveredDays[item.Task][truncateToDay(item.Date)] = true
			}
		}
	}
	for _, t := range tasks {
		if t.Event(c) || (t.ScheduledAt == "" && t.DueAt == "") {
			continue
		}
		dateField := t.ScheduledAt
		if scheduled, err := ParseSchedule(dateField); dateField == "" || (err == nil && scheduled.EndDate != nil) {
			dateField = t.DueAt
		}
		sched, err := ParseSchedule(dateField)
		if err != nil || sched.Recurrence == nil {
			continue
		}
		transitions, err := ParseStateTransitions(t)
		if err != nil || len(transitions) == 0 {
			continue
		}
		for _, tr := range transitions {
			if KeywordStatus(c, tr.To) != Completed {
				continue
			}
			compDay := truncateToDay(tr.Timestamp)
			if compDay.Before(startDay) || compDay.After(endDay) {
				continue
			}
			if coveredDays[t] != nil && coveredDays[t][compDay] {
				continue
			}
			item := AgendaItem{
				Task:        t,
				Date:        tr.Timestamp,
				HasTime:     true,
				IsCompleted: true,
				CompletedAt: tr.Timestamp,
				Schedule:    sched,
				TargetState: tr.To,
			}
			dayMap[compDay] = append(dayMap[compDay], item)
		}
	}

	type clockState struct {
		openDays       []time.Time
		event          bool
		recurringEvent bool
	}
	clockCache := make(map[*Task]clockState)
	for date, items := range dayMap {
		for i := range items {
			t := items[i].Task
			state, ok := clockCache[t]
			if !ok {
				entries, _ := ParseClockEntries(t)
				for _, entry := range entries {
					if entry.Open {
						state.openDays = append(state.openDays, truncateToDay(entry.Start))
					}
				}
				state.event = t.Event(c)
				state.recurringEvent = len(state.openDays) > 0 && state.event && hasRecurringSchedule(t)
				clockCache[t] = state
			}
			if state.recurringEvent {
				items[i].ClockActive = slices.ContainsFunc(state.openDays, date.Equal)
			} else {
				items[i].ClockActive = len(state.openDays) > 0 && (state.event || date.Equal(today))
			}
		}
		dayMap[date] = items
	}

	// Convert map to sorted slice of AgendaDay
	var days []AgendaDay
	for date, items := range dayMap {
		sortAgendaItems(items, c)
		days = append(days, AgendaDay{Date: date, Items: items})
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].Date.Before(days[j].Date)
	})

	return days, nil
}

func addAgendaEntries(c *config.Config, t *Task, dateToken string, isDeadline bool, start, end, today time.Time, includeOverdue bool, dayMap map[time.Time][]AgendaItem) {
	field := "scheduled"
	if isDeadline {
		field = "due"
	}
	sched, err := resolve(t, dateToken, field, today, false)
	if err != nil {
		return
	}

	if sched.EndDate != nil {
		first, last := sched.Bounds()
		if first.Before(start) {
			first = start
		}
		completed := t.IsCompleted(c)
		warning := isDeadline && today.Before(last) && !today.Before(last.AddDate(0, 0, -c.Schedule.DefaultWarningDays))
		for day := first; !day.After(last) && !day.After(end); day = day.AddDate(0, 0, 1) {
			deadline := isDeadline && day.Equal(last)
			dayMap[day] = append(dayMap[day], AgendaItem{Task: t, Date: day, Schedule: sched, IsCompleted: completed, Warning: warning, DueWindow: isDeadline && !deadline, IsDeadline: deadline})
		}
		if includeOverdue && !completed && !t.Event(c) && last.Before(today) && !today.Before(start) && !today.After(end) {
			dayMap[today] = append(dayMap[today], AgendaItem{Task: t, Date: last, Schedule: sched, IsOverdue: true, IsDeadline: isDeadline})
		}
		return
	}
	if sched.Rule != "" {
		transitions, _ := ParseStateTransitions(t)
		for _, occurrence := range sched.ExpandOccurrences(start, end) {
			day := truncateToDay(occurrence)
			item := AgendaItem{Task: t, Date: occurrence, HasTime: sched.HasTime, HasEnd: sched.HasEnd, IsDeadline: isDeadline, Schedule: sched}
			warning := c.Schedule.DefaultWarningDays
			if !isDeadline {
				warning = 0
			}
			if sched.Warning != nil {
				warning = sched.Warning.Days
			}
			item.Warning = warning > 0 && today.Before(day) && !today.Before(day.AddDate(0, 0, -warning))
			if sched.HasEnd {
				item.EndTime = time.Date(day.Year(), day.Month(), day.Day(), sched.EndTime.Hour(), sched.EndTime.Minute(), 0, 0, day.Location())
			}
			if !t.Event(c) {
				for _, transition := range transitions {
					if KeywordStatus(c, transition.To) == Completed && truncateToDay(transition.Timestamp).Equal(day) {
						item.IsCompleted = true
						item.CompletedAt = transition.Timestamp
						item.TargetState = transition.To
					}
				}
			}
			dayMap[day] = append(dayMap[day], item)
		}
		return
	}
	event := t.Event(c)
	warningDays := 0
	if sched.Warning != nil {
		warningDays = sched.Warning.Days
	} else if c.Schedule.DefaultWarningDays > 0 && isDeadline {
		warningDays = c.Schedule.DefaultWarningDays
	}

	if sched.Recurrence != nil {
		// Recurring: expand occurrences in range
		occurrences := sched.ExpandOccurrences(start, end)
		for _, occ := range occurrences {
			day := truncateToDay(occ)
			overdue := day.Before(today) && !event
			if overdue && !includeOverdue {
				continue
			}
			item := AgendaItem{
				Task:       t,
				Date:       occ,
				HasTime:    sched.HasTime,
				HasEnd:     sched.HasEnd,
				EndTime:    sched.EndTime,
				IsOverdue:  overdue && includeOverdue,
				IsDeadline: isDeadline,
				Schedule:   sched,
			}
			if warningDays > 0 {
				warningStart := day.AddDate(0, 0, -warningDays)
				item.Warning = !today.Before(warningStart) && today.Before(day)
			}
			targetDay := day
			if item.IsOverdue {
				targetDay = today
			}
			dayMap[targetDay] = append(dayMap[targetDay], item)
		}

		// For recurring tasks, also check if overdue (most recent missed)
		if includeOverdue && !event {
			schedDay := truncateToDay(sched.Date)
			if schedDay.Before(today) && schedDay.Before(start) {
				if sched.Recurrence.Mode == RecurrenceFromDone {
					// .+ mode: only the stored date matters (no predictable series)
					item := AgendaItem{
						Task:       t,
						Date:       sched.Date,
						HasTime:    sched.HasTime,
						HasEnd:     sched.HasEnd,
						EndTime:    sched.EndTime,
						IsOverdue:  true,
						IsDeadline: isDeadline,
						Schedule:   sched,
					}
					if warningDays > 0 {
						item.Warning = true
					}
					dayMap[today] = append(dayMap[today], item)
				} else {
					// + and ++ modes: walk forward to find most recent missed occurrence
					current := sched.Date
					var lastMissed time.Time
					for !truncateToDay(current).After(today) {
						if truncateToDay(current).Before(today) {
							lastMissed = current
						}
						current = addInterval(current, sched.Recurrence.Interval, sched.Recurrence.Unit)
					}
					if !lastMissed.IsZero() && truncateToDay(lastMissed).Before(start) {
						item := AgendaItem{
							Task:       t,
							Date:       lastMissed,
							HasTime:    sched.HasTime,
							HasEnd:     sched.HasEnd,
							EndTime:    sched.EndTime,
							IsOverdue:  true,
							IsDeadline: isDeadline,
							Schedule:   sched,
						}
						dayMap[today] = append(dayMap[today], item)
					}
				}
			}
		}
	} else {
		// Non-recurring: single date
		schedDay := truncateToDay(sched.Date)
		completed := t.IsCompleted(c)
		isOverdue := schedDay.Before(today) && !completed && !event

		inRange := (schedDay.Before(end) || schedDay.Equal(end)) && (schedDay.After(start) || schedDay.Equal(start))

		if inRange {
			displaced := isOverdue && includeOverdue
			item := AgendaItem{
				Task:        t,
				Date:        sched.Date,
				HasTime:     sched.HasTime,
				HasEnd:      sched.HasEnd,
				EndTime:     sched.EndTime,
				IsOverdue:   displaced,
				IsDeadline:  isDeadline,
				IsCompleted: completed,
				Schedule:    sched,
			}
			if completed {
				item.CompletedAt = lastClockOut(t, schedDay)
				if !item.CompletedAt.IsZero() && item.HasTime {
					item.Date = item.CompletedAt
					item.HasEnd = false
				}
			}
			if warningDays > 0 {
				warningStart := schedDay.AddDate(0, 0, -warningDays)
				item.Warning = !today.Before(warningStart) && today.Before(schedDay)
			}
			targetDay := schedDay
			if displaced {
				targetDay = today
			}
			dayMap[targetDay] = append(dayMap[targetDay], item)
		} else if isOverdue && includeOverdue {
			item := AgendaItem{
				Task:       t,
				Date:       sched.Date,
				HasTime:    sched.HasTime,
				HasEnd:     sched.HasEnd,
				EndTime:    sched.EndTime,
				IsOverdue:  true,
				IsDeadline: isDeadline,
				Schedule:   sched,
			}
			if warningDays > 0 {
				item.Warning = true
			}
			dayMap[today] = append(dayMap[today], item)
		}
	}
}

// lastClockOut returns the end time of the last closed clock entry on the given day.
// Falls back to the day at 00:00 if no clock entries exist.
func lastClockOut(t *Task, day time.Time) time.Time {
	entries, err := ParseClockEntries(t)
	if err != nil {
		return day
	}
	dayStart := truncateToDay(day)
	dayEnd := dayStart.Add(24 * time.Hour)
	var latest time.Time
	for _, e := range entries {
		if e.Open || e.End.IsZero() {
			continue
		}
		if !e.End.Before(dayStart) && e.End.Before(dayEnd) {
			if e.End.After(latest) {
				latest = e.End
			}
		}
	}
	if latest.IsZero() {
		return day
	}
	return latest
}

// sortAgendaItems sorts items within a day: overdue first, then timed (by time), then untimed (by priority), completed last.
func sortAgendaItems(items []AgendaItem, c *config.Config) {
	sort.SliceStable(items, func(i, j int) bool {
		// Completed items last
		if items[i].IsCompleted != items[j].IsCompleted {
			return !items[i].IsCompleted
		}
		// Among completed, sort by completion time
		if items[i].IsCompleted && items[j].IsCompleted {
			return items[i].CompletedAt.Before(items[j].CompletedAt)
		}
		// Overdue items first
		if items[i].IsOverdue != items[j].IsOverdue {
			return items[i].IsOverdue
		}
		// Then timed items before untimed
		if items[i].HasTime != items[j].HasTime {
			return items[i].HasTime
		}
		// Among timed, sort by time
		if items[i].HasTime && items[j].HasTime {
			return items[i].Date.Before(items[j].Date)
		}
		// Among untimed, sort by priority
		return items[i].Task.Priority(c) < items[j].Task.Priority(c)
	})
}

func hasRecurringSchedule(t *Task) bool {
	for _, token := range []string{t.ScheduledAt, t.DueAt} {
		if sched, err := ParseSchedule(token); err == nil && sched.Recurrence != nil {
			return true
		}
	}
	return false
}

func truncateToDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
