package abu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

const (
	// maxHold is the longest Abu holds one wait.
	maxHold = 25 * time.Second
	// retryPause is the wait before asking again after Abu couldn't be
	// reached: a deploy takes a while.
	retryPause = 5 * time.Second
	// minHold is how long an empty answer should have taken. Abu may end a
	// wait early, and asking again at once could turn into a busy loop.
	minHold = time.Second
)

type waitFlags struct {
	channels, requests []string
	cursor             string
	timeout            time.Duration
	follow             bool
}

func newWaitCmd(a *app) *cobra.Command {
	var f waitFlags
	c := &cobra.Command{
		Use:   "wait",
		Short: "Wait until someone else posts, replies or moves a request",
		Long: "Wait until someone else posts, replies or moves a request, print it and\n" +
			"exit. What you do yourself doesn't count. --channel and --request narrow\n" +
			"it down; either matches.\n\n" +
			"It ends with a cursor: pass it with --cursor to go on from there, and\n" +
			"nothing in between is missed. --timeout gives up, exiting 0 with nothing\n" +
			"on stdout. --follow keeps printing until Ctrl-C.\n\n" +
			"--json prints Abu's answer: the messages in data, and cursor. With\n" +
			"--follow it's one message per line.",
		Example: "  chroma abu wait\n" +
			"  chroma abu wait --request Req2Kq2XpAb2 --timeout 10m\n" +
			"  chroma abu wait --channel infra,security --follow",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if f.timeout < 0 {
				return usageError{errors.New("--timeout can't be negative")}
			}
			return a.wait(cmd.Context(), &f)
		},
	}
	fl := c.Flags()
	fl.StringSliceVar(&f.channels, "channel", nil, "only these channels (a list, or repeated)")
	fl.StringSliceVar(&f.requests, "request", nil, "only these requests, by id (a list, or repeated)")
	fl.StringVar(&f.cursor, "cursor", "", "go on from an earlier wait")
	fl.DurationVar(&f.timeout, "timeout", 0, "give up after this long, like 90s or 10m (default: never)")
	fl.BoolVar(&f.follow, "follow", false, "keep going until Ctrl-C")
	return c
}

// wait asks Abu again and again until there's something, or for as long
// as --follow goes on. It keeps f.cursor up to date, so when a renewed
// token has the command run again, it goes on from where it was.
func (a *app) wait(ctx context.Context, f *waitFlags) error {
	cl, org, err := a.inOrg(ctx)
	if err != nil {
		return err
	}
	path := api.OrgPath(org) + "/activity"
	ask := func(hold time.Duration) ([]byte, *api.Activity, error) {
		var act api.Activity
		raw, err := cl.Get(ctx, path, api.Query{
			"channels": strings.Join(f.channels, ","), "requests": strings.Join(f.requests, ","),
			"cursor": f.cursor, "timeout": strconv.Itoa(int(hold / time.Second)),
		}, &act)
		if err == nil && act.Cursor != "" {
			f.cursor = act.Cursor
		}
		return raw, &act, err
	}
	// Ctrl-C is how following ends, so it's no failure there.
	stopped := func() error {
		if f.follow {
			return nil
		}
		return ctx.Err()
	}
	start := a.env.Now()
	if f.cursor == "" {
		// Without a cursor, waiting starts when Abu hears it, so a call
		// lost on the way and sent again would skip what came in between.
		if _, _, err := ask(0); err != nil {
			return err
		}
	}
	for {
		hold := maxHold
		if f.timeout > 0 {
			left := f.timeout - a.env.Now().Sub(start)
			hold = min(hold, max(left, 0).Truncate(time.Second))
		}
		asked := a.env.Now()
		raw, act, err := ask(hold)
		over := f.timeout > 0 && a.env.Now().Sub(start) >= f.timeout-time.Second
		switch {
		case err != nil && ctx.Err() != nil:
			return stopped()
		case err != nil && passing(err) && !over:
			a.progress("%s; trying again", render.Safe(err.Error()))
			if a.env.Sleep(ctx, retryPause) != nil {
				return stopped()
			}
			continue
		case err != nil:
			return err
		}
		if len(act.Data) > 0 {
			if err := a.printActivity(raw, act, f.follow); err != nil {
				return err
			}
			if !f.follow {
				a.goOn(f)
				return nil
			}
		}
		if over {
			a.goOn(f)
			return nil
		}
		if len(act.Data) == 0 && a.env.Now().Sub(asked) < minHold {
			if a.env.Sleep(ctx, minHold) != nil {
				return stopped()
			}
		}
	}
}

// passing is a failure that may be over in a moment: Abu out of reach, or
// restarting.
func passing(err error) bool {
	var apiErr *api.Error
	return errors.Is(err, api.ErrNetwork) || errors.As(err, &apiErr) && apiErr.Status >= http.StatusInternalServerError
}

func (a *app) printActivity(raw []byte, act *api.Activity, follow bool) error {
	if a.rt.Flags.JSON && !follow {
		return a.printJSON(raw)
	}
	for _, item := range act.Data {
		if a.rt.Flags.JSON {
			var b bytes.Buffer
			if err := json.Compact(&b, item); err != nil {
				return err
			}
			a.out("%s", b.String())
			continue
		}
		var m api.Message
		if err := json.Unmarshal(item, &m); err != nil {
			return &api.Error{Status: http.StatusOK, Code: "http_error", Message: "Abu's activity isn't the JSON expected (" + err.Error() + ")"}
		}
		a.out("%s", a.messageText(m, true))
	}
	return nil
}

// goOn says how to wait for what comes next.
func (a *app) goOn(f *waitFlags) {
	if f.cursor == "" {
		return
	}
	cmd := "chroma abu wait"
	if a.flags.org != "" {
		cmd += " --org " + a.flags.org
	}
	if len(f.channels) > 0 {
		cmd += " --channel " + strings.Join(f.channels, ",")
	}
	if len(f.requests) > 0 {
		cmd += " --request " + strings.Join(f.requests, ",")
	}
	a.progress("Go on from here: %s --cursor %s", render.Safe(cmd), render.Safe(f.cursor))
}
