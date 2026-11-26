package courses

import "testing"

func TestCoursePublishFields(t *testing.T) {
	tests := []struct {
		name   string
		counts coursePublishCounts
		want   map[string]string
	}{
		{name: "complete", counts: coursePublishCounts{modules: 1, lessons: 1}, want: map[string]string{}},
		{name: "empty course", want: map[string]string{
			"modules": "Course must have at least one module",
			"lessons": "Course must have at least one lesson",
		}},
		{name: "empty module", counts: coursePublishCounts{modules: 2, lessons: 1, emptyModules: 1}, want: map[string]string{
			"modules": "Every module must have at least one lesson",
		}},
		{name: "incomplete lesson", counts: coursePublishCounts{modules: 1, lessons: 1, incompleteLessons: 1}, want: map[string]string{
			"lessons": "Every lesson must have complete content and a valid completion mode",
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := coursePublishFields(tt.counts)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for key, want := range tt.want {
				if got[key] != want {
					t.Errorf("%s = %q, want %q", key, got[key], want)
				}
			}
		})
	}
}
