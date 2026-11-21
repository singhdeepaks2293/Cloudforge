package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// ComputeSummary counts running lab workloads.
type ComputeSummary struct {
	VMsRunning        int `json:"vms_running"`
	ContainersRunning int `json:"containers_running"`
}

// QuotaSummary is the effective resource quota for a user.
type QuotaSummary struct {
	Tier              string `json:"tier"`
	MaxVCPUs          int    `json:"max_vcpus"`
	MaxMemoryMB       int    `json:"max_memory_mb"`
	MaxStorageGB      int    `json:"max_storage_gb"`
	MaxLabMinutes     int    `json:"max_lab_minutes"`
	MaxConcurrentLabs int    `json:"max_concurrent_labs"`
}

// CourseProgress is per-enrolled-course completion.
type CourseProgress struct {
	ID        uuid.UUID `json:"id"`
	Title     string    `json:"title"`
	Total     int       `json:"total_lessons"`
	Completed int       `json:"completed_lessons"`
	Percent   int       `json:"percent"`
}

// Activity is a recent lab event.
type Activity struct {
	ID        int64     `json:"id"`
	EventType string    `json:"event_type"`
	Severity  string    `json:"severity"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

// Achievement is an awarded achievement.
type Achievement struct {
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	XP          int       `json:"xp"`
	AwardedAt   time.Time `json:"awarded_at"`
}

// LessonSummary is a recommended lesson.
type LessonSummary struct {
	ID               uuid.UUID `json:"id"`
	Title            string    `json:"title"`
	CourseTitle      string    `json:"course_title"`
	ModuleTitle      string    `json:"module_title"`
	EstimatedMinutes int       `json:"estimated_minutes"`
}

// Dashboard is the complete dashboard payload. All values are queried from
// PostgreSQL; there are no hardcoded statistics.
type Dashboard struct {
	LabSessions        map[string]int  `json:"lab_sessions"`
	ActiveLabs         int             `json:"active_labs"`
	Compute            ComputeSummary  `json:"compute"`
	StorageGB          float64         `json:"storage_gb"`
	Quota              QuotaSummary    `json:"quota"`
	Courses            []CourseProgress `json:"courses"`
	RecentActivity     []Activity      `json:"recent_activity"`
	Achievements       []Achievement   `json:"achievements"`
	RecommendedLessons []LessonSummary `json:"recommended_lessons"`
	XPTotal            int             `json:"xp_total"`
}

var activeLabStates = []string{"PROVISIONING", "READY", "RUNNING", "VALIDATING"}

// Dashboard aggregates the current user's real platform state.
func (s *Store) Dashboard(ctx context.Context, userID uuid.UUID) (Dashboard, error) {
	out := Dashboard{
		LabSessions:        map[string]int{},
		Courses:            []CourseProgress{},
		RecentActivity:     []Activity{},
		Achievements:       []Achievement{},
		RecommendedLessons: []LessonSummary{},
	}

	rows, err := s.pool.Query(ctx,
		`SELECT state, count(*) FROM lab_sessions WHERE user_id = $1 GROUP BY state`, userID)
	if err != nil {
		return out, fmt.Errorf("query lab sessions: %w", err)
	}
	for rows.Next() {
		var state string
		var count int64
		if err := rows.Scan(&state, &count); err != nil {
			rows.Close()
			return out, fmt.Errorf("scan lab sessions: %w", err)
		}
		out.LabSessions[state] = int(count)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate lab sessions: %w", err)
	}
	for _, state := range activeLabStates {
		out.ActiveLabs += out.LabSessions[state]
	}

	var vms, containers int64
	if err := s.pool.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE resource_type = 'vm' AND state = 'active'),
			count(*) FILTER (WHERE resource_type = 'container' AND state = 'active')
		FROM lab_resources WHERE owner_id = $1`, userID).Scan(&vms, &containers); err != nil {
		return out, fmt.Errorf("query compute: %w", err)
	}
	out.Compute = ComputeSummary{VMsRunning: int(vms), ContainersRunning: int(containers)}

	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(
			CASE WHEN configuration->>'size_gb' ~ '^[0-9]+(\.[0-9]+)?$'
			     THEN (configuration->>'size_gb')::double precision ELSE 0 END), 0)
		FROM lab_resources
		WHERE owner_id = $1 AND state = 'active'
		  AND resource_type IN ('ebs', 'volume', 'disk')`, userID).Scan(&out.StorageGB); err != nil {
		return out, fmt.Errorf("query storage: %w", err)
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT tier, max_vcpus, max_memory_mb, max_storage_gb, max_lab_minutes, max_concurrent_labs
		FROM resource_quotas
		WHERE scope = 'global' AND scope_id = 'default'
		ORDER BY CASE tier WHEN 'beginner' THEN 0 WHEN 'intermediate' THEN 1 ELSE 2 END
		LIMIT 1`).Scan(&out.Quota.Tier, &out.Quota.MaxVCPUs, &out.Quota.MaxMemoryMB,
		&out.Quota.MaxStorageGB, &out.Quota.MaxLabMinutes, &out.Quota.MaxConcurrentLabs); err != nil {
		return out, fmt.Errorf("query quota: %w", err)
	}

	courseRows, err := s.pool.Query(ctx, `
		SELECT c.id, c.title,
		       count(l.id)::int AS total_lessons,
		       count(up.completed_at)::int AS completed_lessons
		FROM course_enrollments e
		JOIN courses c ON c.id = e.course_id
		LEFT JOIN course_modules m ON m.course_id = c.id
		LEFT JOIN lessons l ON l.module_id = m.id
		LEFT JOIN user_progress up
		       ON up.lesson_id = l.id AND up.user_id = e.user_id AND up.status = 'completed'
		WHERE e.user_id = $1
		GROUP BY c.id, c.title
		ORDER BY c.title`, userID)
	if err != nil {
		return out, fmt.Errorf("query courses: %w", err)
	}
	for courseRows.Next() {
		var course CourseProgress
		if err := courseRows.Scan(&course.ID, &course.Title, &course.Total, &course.Completed); err != nil {
			courseRows.Close()
			return out, fmt.Errorf("scan course: %w", err)
		}
		if course.Total > 0 {
			course.Percent = course.Completed * 100 / course.Total
		}
		out.Courses = append(out.Courses, course)
	}
	courseRows.Close()
	if err := courseRows.Err(); err != nil {
		return out, fmt.Errorf("iterate courses: %w", err)
	}

	activityRows, err := s.pool.Query(ctx, `
		SELECT id, event_type, severity, message, created_at
		FROM lab_events
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT 10`, userID)
	if err != nil {
		return out, fmt.Errorf("query activity: %w", err)
	}
	for activityRows.Next() {
		var activity Activity
		if err := activityRows.Scan(&activity.ID, &activity.EventType, &activity.Severity,
			&activity.Message, &activity.CreatedAt); err != nil {
			activityRows.Close()
			return out, fmt.Errorf("scan activity: %w", err)
		}
		out.RecentActivity = append(out.RecentActivity, activity)
	}
	activityRows.Close()
	if err := activityRows.Err(); err != nil {
		return out, fmt.Errorf("iterate activity: %w", err)
	}

	achievementRows, err := s.pool.Query(ctx, `
		SELECT a.code, a.name, a.description, a.xp, ua.awarded_at
		FROM user_achievements ua
		JOIN achievements a ON a.id = ua.achievement_id
		WHERE ua.user_id = $1
		ORDER BY ua.awarded_at DESC`, userID)
	if err != nil {
		return out, fmt.Errorf("query achievements: %w", err)
	}
	for achievementRows.Next() {
		var achievement Achievement
		if err := achievementRows.Scan(&achievement.Code, &achievement.Name,
			&achievement.Description, &achievement.XP, &achievement.AwardedAt); err != nil {
			achievementRows.Close()
			return out, fmt.Errorf("scan achievement: %w", err)
		}
		out.Achievements = append(out.Achievements, achievement)
	}
	achievementRows.Close()
	if err := achievementRows.Err(); err != nil {
		return out, fmt.Errorf("iterate achievements: %w", err)
	}

	lessonRows, err := s.pool.Query(ctx, `
		SELECT l.id, l.title, c.title, m.title, l.estimated_minutes
		FROM lessons l
		JOIN course_modules m ON m.id = l.module_id
		JOIN courses c ON c.id = m.course_id
		LEFT JOIN user_progress up
		       ON up.lesson_id = l.id AND up.user_id = $1 AND up.status = 'completed'
		WHERE l.published AND c.published AND up.lesson_id IS NULL
		ORDER BY c.title, m.position, l.position
		LIMIT 5`, userID)
	if err != nil {
		return out, fmt.Errorf("query recommended lessons: %w", err)
	}
	for lessonRows.Next() {
		var lesson LessonSummary
		if err := lessonRows.Scan(&lesson.ID, &lesson.Title, &lesson.CourseTitle,
			&lesson.ModuleTitle, &lesson.EstimatedMinutes); err != nil {
			lessonRows.Close()
			return out, fmt.Errorf("scan lesson: %w", err)
		}
		out.RecommendedLessons = append(out.RecommendedLessons, lesson)
	}
	lessonRows.Close()
	if err := lessonRows.Err(); err != nil {
		return out, fmt.Errorf("iterate lessons: %w", err)
	}

	if err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0)::int FROM xp_transactions WHERE user_id = $1`,
		userID).Scan(&out.XPTotal); err != nil {
		return out, fmt.Errorf("query xp: %w", err)
	}

	return out, nil
}
