package library_test

import (
	"context"
	"io"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MateEke/picture-frame/internal/library"
	"github.com/MateEke/picture-frame/internal/slideplan"
	"github.com/MateEke/picture-frame/internal/slideshow"
	"github.com/MateEke/picture-frame/internal/state"
	"github.com/MateEke/picture-frame/internal/testutil"
)

// slowRemote takes a while per download, as a Pi on a slow link does.
type slowRemote struct {
	fakeRemote
	delay time.Duration
}

func (r *slowRemote) Fetch(ctx context.Context, id string) (io.ReadCloser, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(r.delay):
	}
	return r.fakeRemote.Fetch(ctx, id)
}

// startFrame runs a syncer and a slideshow over one library and returns a func
// reporting the last slide shown.
func startFrame(t *testing.T, remote library.RemoteAlbum) (*library.Syncer, *library.Library, func() []string) {
	t.Helper()
	root, lib := setup(t)
	log := testutil.NopLogger()
	bus := state.NewBus()
	planner := slideplan.NewPlanner(slideshow.NewLibrarySource(lib),
		func(string) (float64, bool) { return 0, false }, slideplan.Threshold{Factor: 1.5}, false)
	slides := slideshow.New(log, lib, planner, bus, 2*time.Minute)
	syncer := library.NewSyncer(log, remote, lib, root, time.Hour, slides)

	events, unsubscribe := bus.Subscribe()
	var shown []string
	go func() {
		for ev := range events {
			if p, ok := ev.Payload.(state.ImagePayload); ok {
				shown = p.Names
			}
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); unsubscribe() })
	go slides.Run(ctx)
	go syncer.Run(ctx)
	return syncer, lib, func() []string { synctest.Wait(); return shown }
}

func TestReplacingWholeAlbumMovesSlideshowOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &slowRemote{delay: 90 * time.Second} // two downloads outlast a slide
		oldPhoto, newA, newB := asset(idA, 1), asset(idB, 2), asset("00000000-0000-0000-0000-00000000000c", 3)
		remote.set(oldPhoto)
		syncer, lib, shown := startFrame(t, remote)
		time.Sleep(150 * time.Second) // the next slide is due a minute into the swap
		if got := shown(); !slices.Equal(got, []string{library.SyncedFilename(oldPhoto)}) {
			t.Fatalf("shown = %v, want the first photo", got)
		}

		remote.set(newA, newB)
		syncer.Trigger()
		for range 3 {
			time.Sleep(50 * time.Second)
			if synctest.Wait(); lib.Len() == 0 {
				t.Error("library was empty while the replacements downloaded")
			}
		}
		time.Sleep(31 * time.Second) // both downloads are in
		got := shown()
		if len(got) != 1 || !lib.Has(got[0]) {
			t.Errorf("shown = %v, want a photo still in the album", got)
		}
	})
}

func TestFirstSyncShowsFirstPhotoWithoutWaitingForTheRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		remote := &slowRemote{delay: time.Minute}
		remote.set(asset(idA, 1), asset(idB, 2))
		_, _, shown := startFrame(t, remote)
		time.Sleep(61 * time.Second)
		if got := shown(); !slices.Equal(got, []string{library.SyncedFilename(asset(idA, 1))}) {
			t.Errorf("shown = %v, want the first photo", got)
		}
	})
}

func TestShutdownMidSyncKeepsOldPhotos(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		root, lib := setup(t)
		remote := &slowRemote{}
		oldPhoto := asset(idA, 1)
		remote.set(oldPhoto)
		syncer := library.NewSyncer(testutil.NopLogger(), remote, lib, root, time.Hour, nil)
		ctx, cancel := context.WithCancel(t.Context())
		go syncer.Run(ctx)
		synctest.Wait()

		remote.delay = time.Minute
		remote.set(asset(idB, 2))
		syncer.Trigger()
		time.Sleep(time.Second)
		cancel()
		synctest.Wait()
		if got := names(t, root); !slices.Equal(got, []string{library.SyncedFilename(oldPhoto)}) {
			t.Errorf("files = %v, want the old photo kept", got)
		}
	})
}
