package runtime_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"sync"
	"testing"

	. "github.com/smartystreets/goconvey/convey"

	"github.com/MontFerret/ferret/pkg/compiler"
	"github.com/MontFerret/ferret/pkg/runtime"
	"github.com/MontFerret/ferret/pkg/runtime/core"
	"github.com/MontFerret/ferret/pkg/runtime/logging"
	"github.com/MontFerret/ferret/pkg/runtime/values"
)

type Result struct {
	Value []byte
	Error error
}

func TestProgram(t *testing.T) {
	Convey("Should recover from panic", t, func() {
		c := compiler.New()
		c.RegisterFunction("panic", func(ctx context.Context, args ...core.Value) (core.Value, error) {
			panic("test")
		})

		p := c.MustCompile(`RETURN PANIC()`)

		_, err := p.Run(context.Background())

		So(err, ShouldBeError)
		So(err.Error(), ShouldEqual, "test")
	})

	Convey("Should stop an execution when context is cancelled", t, func() {
		c := compiler.New()
		p := c.MustCompile(`WAIT(1000) RETURN TRUE`)

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := p.Run(ctx)

		So(err, ShouldEqual, core.ErrTerminated)
	})
}

func TestProgramRunID(t *testing.T) {
	// A pool record needs a live browser, so this checks the mechanism the CDP driver uses
	// to write one: the logger of the run, taken from the context.
	Convey("A record written from inside the run carries its identifier", t, func() {
		var log bytes.Buffer
		c := compiler.New()
		c.RegisterFunction("emit", func(ctx context.Context, _ ...core.Value) (core.Value, error) {
			// A function registered by the caller gets the run context, so the logger it
			// takes from the context carries the fields of the run.
			logger := logging.FromContext(ctx)
			logger.Print("emitted")
			return values.True, nil
		})
		p := c.MustCompile(`LET printed = PRINT("printed") RETURN EMIT()`)

		_, err := p.Run(context.Background(), runtime.WithLog(&log), runtime.WithLogLevel(logging.DebugLevel))
		So(err, ShouldBeNil)

		dec := json.NewDecoder(&log)
		identifiers := map[string]string{}
		for _, message := range []string{"printed", "emitted"} {
			var record struct {
				RunID   string `json:"run_id"`
				Message string `json:"message"`
			}
			So(dec.Decode(&record), ShouldBeNil)
			So(record.Message, ShouldEqual, message)
			identifiers[message] = record.RunID
		}
		So(identifiers["printed"], ShouldNotBeEmpty)
		So(identifiers["emitted"], ShouldEqual, identifiers["printed"])
	})

	program := compiler.New().MustCompile(`
LET first = PRINT("first")
LET second = PRINT("second")
RETURN TRUE`)

	for _, tc := range []struct {
		name   string
		fields map[string]interface{}
		label  string
	}{
		{name: "without caller fields"},
		{name: "with shared caller fields", fields: map[string]interface{}{"run_id": "caller-id", "label": "fixture"}, label: "fixture"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			Convey("Each concurrent run has one distinct log identifier", t, func() {
				var before map[string]interface{}
				if tc.fields != nil {
					before = make(map[string]interface{}, len(tc.fields))
					for k, v := range tc.fields {
						before[k] = v
					}
				}
				var runs [4]struct {
					log    bytes.Buffer
					result []byte
					err    error
				}
				var wg sync.WaitGroup
				for i := range runs {
					wg.Add(1)
					go func(i int) {
						defer wg.Done()
						run := &runs[i]
						run.result, run.err = program.Run(context.Background(), runtime.WithLog(&run.log),
							runtime.WithLogLevel(logging.DebugLevel), runtime.WithLogFields(tc.fields))
					}(i)
				}
				wg.Wait()

				seen := make(map[string]bool)
				for i := range runs {
					run := &runs[i]
					So(run.err, ShouldBeNil)
					So(string(run.result), ShouldEqual, "true")

					dec := json.NewDecoder(&run.log)
					var runID string
					for _, message := range []string{"first", "second"} {
						var record struct {
							RunID   string `json:"run_id"`
							Message string `json:"message"`
							Label   string `json:"label"`
						}
						So(dec.Decode(&record), ShouldBeNil)
						So(record.Message, ShouldEqual, message)
						So(record.Label, ShouldEqual, tc.label)
						if runID == "" {
							runID = record.RunID
							id, err := hex.DecodeString(runID)
							So(err, ShouldBeNil)
							So(len(id), ShouldEqual, 16)
						} else {
							So(record.RunID, ShouldEqual, runID)
						}
					}
					So(seen[runID], ShouldBeFalse)
					seen[runID] = true
				}
				if tc.fields != nil {
					So(tc.fields, ShouldResemble, before)
				}
			})
		})
	}
}
