package slideshow_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MateEke/picture-frame/internal/library"
	"github.com/MateEke/picture-frame/internal/slideplan"
	"github.com/MateEke/picture-frame/internal/slideshow"
	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/testutil"
)

// unknownRatios keeps every image solo (the single-name tests below).
func unknownRatios(string) (float64, bool) { return 0, false }

func newPlannerFor(lib *library.Library, ratioOf func(string) (float64, bool)) *slideplan.Planner {
	src := slideshow.NewLibrarySource(lib)
	return slideplan.NewPlanner(src, ratioOf, slideplan.Threshold{Factor: 1.5}, true)
}

func newSlideshow(lib *library.Library) (*slideshow.Slideshow, *state.Bus) {
	bus := state.NewBus()
	ss := slideshow.New(testutil.NopLogger(), lib, newPlannerFor(lib, unknownRatios), bus, 20*time.Millisecond)
	return ss, bus
}

func receiveNames(t *testing.T, ch <-chan state.Event, timeout time.Duration) []string {
	t.Helper()
	select {
	case e := <-ch:
		return e.Payload.(state.ImagePayload).Names
	case <-time.After(timeout):
		t.Fatal("timeout waiting for image event")
		return nil
	}
}

func receiveImage(t *testing.T, ch <-chan state.Event, timeout time.Duration) string {
	t.Helper()
	names := receiveNames(t, ch, timeout)
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func TestRunPublishesCurrentImmediately(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	ctx := t.Context()
	go ss.Run(ctx)

	name := receiveImage(t, ch, time.Second)
	if name != "a.jpg" {
		t.Errorf("expected a.jpg on startup, got %s", name)
	}
}

func TestRunDoesNotPublishWhenEmpty(t *testing.T) {
	lib := library.New(nil, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	ctx := t.Context()
	go ss.Run(ctx)

	select {
	case e := <-ch:
		t.Fatalf("expected no event for empty library, got %v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestRunAdvancesOnTick(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	ctx := t.Context()
	go ss.Run(ctx)

	receiveImage(t, ch, time.Second)         // initial "a.jpg"
	name := receiveImage(t, ch, time.Second) // first tick → "b.jpg"
	if name != "b.jpg" {
		t.Errorf("expected b.jpg after tick, got %s", name)
	}
}

func TestNextAdvancesImmediately(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	ctx := t.Context()
	go ss.Run(ctx)

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	ss.Next()
	name := receiveImage(t, ch, time.Second)
	if name != "b.jpg" {
		t.Errorf("expected b.jpg after Next(), got %s", name)
	}
}

func TestNextDoesNotPublishWhenEmpty(t *testing.T) {
	lib := library.New(nil, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	ctx := t.Context()
	go ss.Run(ctx)

	ss.Next()
	select {
	case e := <-ch:
		t.Fatalf("expected no event for empty library, got %v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestApplyUsesNewInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
		ss, bus := idleSlideshow(lib)
		ch, unsub := bus.Subscribe()
		defer unsub()
		go ss.Run(t.Context())
		receiveImage(t, ch, time.Second) // initial a.jpg

		ss.Apply(slideshow.Settings{Interval: 2 * time.Second, SplitScreen: true, Threshold: slideplan.Threshold{Factor: 1.5}})
		if name := receiveImage(t, ch, time.Second); name != "b.jpg" {
			t.Errorf("Apply should advance at once, got %s", name)
		}
		if name := receiveImage(t, ch, 3*time.Second); name != "c.jpg" {
			t.Errorf("the next slide should follow after the new interval, got %s", name)
		}
	})
}

func TestApplyChangesSlideOnce(t *testing.T) {
	unchanged := slideshow.Settings{Interval: 10 * time.Second, SplitScreen: true, Threshold: slideplan.Threshold{Factor: 1.5}}
	shuffled, solo := unchanged, unchanged
	shuffled.Randomize = true
	solo.SplitScreen = false

	cases := []struct {
		name     string
		settings slideshow.Settings
		photos   int
	}{
		{"nothing changed", unchanged, 2},
		{"shuffle turned on", shuffled, 2},
		{"split screen turned off", solo, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				lib := library.New([]library.Image{{Name: "p1.jpg"}, {Name: "p2.jpg"}, {Name: "p3.jpg"}, {Name: "p4.jpg"}}, false)
				bus := state.NewBus()
				portrait := func(string) (float64, bool) { return 0.5, true }
				planner := newPlannerFor(lib, portrait)
				planner.SetScreenAspect(16.0 / 9)
				ss := slideshow.New(testutil.NopLogger(), lib, planner, bus, 10*time.Second)
				ch, unsub := bus.Subscribe()
				defer unsub()
				go ss.Run(t.Context())
				receiveNames(t, ch, time.Second)

				ss.Apply(tc.settings)
				if names := receiveNames(t, ch, time.Second); len(names) != tc.photos {
					t.Errorf("slide = %v, want %d photo(s)", names, tc.photos)
				}
				synctest.Wait()
				select {
				case e := <-ch:
					t.Errorf("a second slide followed: %v", e.Payload)
				default:
				}
			})
		})
	}
}

// idleSlideshow uses an interval long enough that no natural tick fires during a
// test, so only explicit Next/RestartCycle/Apply drive events.
func idleSlideshow(lib *library.Library) (*slideshow.Slideshow, *state.Bus) {
	bus := state.NewBus()
	ss := slideshow.New(testutil.NopLogger(), lib, newPlannerFor(lib, unknownRatios), bus, 10*time.Second)
	return ss, bus
}

func TestRestartCycleRestartsFromTop(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
	ss, bus := idleSlideshow(lib)
	ch, unsub := bus.Subscribe()
	defer unsub()
	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial a.jpg
	ss.Next()
	receiveImage(t, ch, time.Second) // b.jpg
	ss.RestartCycle()
	if name := receiveImage(t, ch, time.Second); name != "a.jpg" {
		t.Errorf("RestartCycle should restart from the top, got %s", name)
	}
}

func TestRunSkipsDeletedImage(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	lib.Remove("b.jpg")              // delete the next image out from under the cached plan
	ss.Next()
	name := receiveImage(t, ch, time.Second)
	if name != "c.jpg" {
		t.Errorf("expected b.jpg to be skipped server-side, got %s", name)
	}
}

func TestRunSkipsManyDeletedImages(t *testing.T) {
	lib := library.New([]library.Image{
		{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}, {Name: "d.jpg"}, {Name: "e.jpg"},
	}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	for _, name := range []string{"b.jpg", "c.jpg", "d.jpg", "e.jpg"} {
		lib.Remove(name)
	}
	ss.Next()
	name := receiveImage(t, ch, time.Second)
	if name != "a.jpg" {
		t.Errorf("expected only the surviving a.jpg, got a deleted image: %s", name)
	}
}

func TestPublishesPairedSlide(t *testing.T) {
	lib := library.New([]library.Image{{Name: "p1.jpg"}, {Name: "p2.jpg"}}, false)
	bus := state.NewBus()
	portrait := func(string) (float64, bool) { return 0.66, true }
	planner := newPlannerFor(lib, portrait)
	planner.SetScreenAspect(16.0 / 9.0)
	ss := slideshow.New(testutil.NopLogger(), lib, planner, bus, 20*time.Millisecond)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	names := receiveNames(t, ch, time.Second)
	if len(names) != 2 || names[0] != "p1.jpg" || names[1] != "p2.jpg" {
		t.Errorf("expected paired slide [p1.jpg p2.jpg], got %v", names)
	}
}

// Library starts empty; an image is added later. The slideshow should resume
// ticking only after Next() is signaled, and publish the new image immediately.
func TestRunResumesAfterAddToEmptyLibrary(t *testing.T) {
	lib := library.New(nil, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	ctx := t.Context()
	go ss.Run(ctx)

	// Verify no events while empty even past the interval.
	select {
	case e := <-ch:
		t.Fatalf("did not expect events on empty library, got %v", e)
	case <-time.After(50 * time.Millisecond):
	}

	lib.Add("a.jpg")
	ss.Next()
	name := receiveImage(t, ch, time.Second)
	if name != "a.jpg" {
		t.Errorf("expected a.jpg after add+Next, got %s", name)
	}
}

func TestPrevStepsBack(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	ss.Next()
	receiveImage(t, ch, time.Second) // "b.jpg"
	ss.Prev()
	if name := receiveImage(t, ch, time.Second); name != "a.jpg" {
		t.Errorf("expected a.jpg after Prev(), got %s", name)
	}
}

func TestPrevAtStartWrapsToLastSlide(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg", cursor at the start
	ss.Prev()
	if name := receiveImage(t, ch, time.Second); name != "b.jpg" {
		t.Errorf("expected the wrap to b.jpg, got %s", name)
	}
}

func TestPrevDoesNotPublishWhenEmpty(t *testing.T) {
	lib := library.New(nil, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	ss.Prev()
	select {
	case e := <-ch:
		t.Fatalf("expected no event for empty library, got %v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

// A back tap must skip backwards, not forward past where we started.
func TestPrevSkipsDeletedImageBackwards(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	ss.Next()
	receiveImage(t, ch, time.Second) // "b.jpg"
	ss.Next()
	receiveImage(t, ch, time.Second) // "c.jpg"

	lib.Remove("b.jpg") // delete out from under the cached plan
	ss.Prev()
	if name := receiveImage(t, ch, time.Second); name != "a.jpg" {
		t.Errorf("expected b.jpg to be skipped backwards, got %s", name)
	}
}

func TestPrevWithEveryOtherImageDeletedTerminates(t *testing.T) {
	lib := library.New([]library.Image{
		{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}, {Name: "d.jpg"},
	}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	for _, name := range []string{"b.jpg", "c.jpg", "d.jpg"} {
		lib.Remove(name)
	}
	ss.Prev()
	if name := receiveImage(t, ch, time.Second); name != "a.jpg" {
		t.Errorf("expected the surviving a.jpg, got %s", name)
	}
}

func TestPrevResetsTheDwellTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
		bus := state.NewBus()
		ss := slideshow.New(testutil.NopLogger(), lib, newPlannerFor(lib, unknownRatios), bus, time.Minute)

		ch, unsub := bus.Subscribe()
		defer unsub()

		// Cancel inside the bubble: t.Context() would outlive it.
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go ss.Run(ctx)

		receiveImage(t, ch, time.Second) // initial "a.jpg"
		time.Sleep(50 * time.Second)
		synctest.Wait()
		ss.Prev()
		receiveImage(t, ch, time.Second) // wrap to "c.jpg"

		// The old tick would have fired at 60s. A reset pushes it to 110s.
		time.Sleep(30 * time.Second)
		synctest.Wait()
		select {
		case e := <-ch:
			t.Fatalf("timer was not reset, got %v", e)
		default:
		}
	})
}

func TestRestartCycleWithEmptyLibraryPauses(t *testing.T) {
	lib := library.New(nil, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	ss.RestartCycle()
	select {
	case e := <-ch:
		t.Fatalf("expected no event for an empty library, got %v", e)
	case <-time.After(50 * time.Millisecond):
	}
}

// Every image gone: only the skip budget can stop the walk.
func TestPrevWithEveryImageDeletedTerminates(t *testing.T) {
	lib := library.New([]library.Image{{Name: "a.jpg"}, {Name: "b.jpg"}, {Name: "c.jpg"}}, false)
	ss, bus := newSlideshow(lib)

	ch, unsub := bus.Subscribe()
	defer unsub()

	go ss.Run(t.Context())

	receiveImage(t, ch, time.Second) // initial "a.jpg"
	for _, name := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		lib.Remove(name)
	}
	ss.Prev()

	// Which deleted slide it gives up on is not the point, only that it gives up.
	receiveImage(t, ch, time.Second)
}
