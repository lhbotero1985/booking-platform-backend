package domain

import (
	"sync"
	"testing"
)

// TestSlugFromNameConcurrent: SlugFromName is called by concurrent business creations; under
// -race (CI) a shared transformer is reported, and the results must not mix.
func TestSlugFromNameConcurrent(t *testing.T) {
	names := map[string]Slug{
		"Peluquería Ñandú":        "peluqueria-nandu",
		"Barbería Autoservicio 0": "barberia-autoservicio-0",
		"Spa Ágora":               "spa-agora",
		"Uñas Café":               "unas-cafe",
	}
	var wg sync.WaitGroup
	for range 50 {
		for name, want := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if got := SlugFromName(name); got != want {
					t.Errorf("SlugFromName(%q) = %q, want %q", name, got, want)
				}
			}()
		}
	}
	wg.Wait()
}
