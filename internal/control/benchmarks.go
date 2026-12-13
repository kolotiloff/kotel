package control

import (
	"context"
	"encoding/json"
)

// Keep command-specific capability checks for partial clients.
func dispatchBenchmark(ctx context.Context, handler any, request Request) Response {
	var data any
	var err error
	switch request.Cmd {
	case "benchmarks-shared":
		h, ok := handler.(interface {
			SharedBenchmarkResults(context.Context, string, string) (any, error)
		})
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.SharedBenchmarkResults(ctx, request.Computer, request.Before)
	case "benchmarks-state":
		h, ok := handler.(interface{ BenchmarksState() (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksState()
	case "benchmarks-progress":
		h, ok := handler.(interface{ BenchmarksProgress() (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksProgress()
	case "benchmarks-judge":
		h, ok := handler.(interface{ BenchmarksSetJudge(string) (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksSetJudge(request.Alias)
	case "benchmarks-start":
		h, ok := handler.(interface {
			BenchmarksStart(json.RawMessage) (any, error)
		})
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksStart(request.Payload)
	case "benchmarks-cancel":
		h, ok := handler.(interface{ BenchmarksCancel() (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksCancel()
	case "benchmarks-profile-save":
		h, ok := handler.(interface {
			BenchmarksSaveProfile(json.RawMessage) (any, error)
		})
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksSaveProfile(request.Payload)
	case "benchmarks-profile-delete":
		h, ok := handler.(interface{ BenchmarksDeleteProfile(string) (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksDeleteProfile(request.Alias)
	case "benchmarks-run-delete":
		h, ok := handler.(interface{ BenchmarksDeleteRun(string) (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksDeleteRun(request.Alias)
	case "benchmarks-run-report":
		if len(request.Payload) > 0 {
			var page struct {
				Offset int `json:"offset"`
			}
			if json.Unmarshal(request.Payload, &page) != nil || page.Offset < 0 {
				return Response{Error: "invalid page"}
			}
			h, ok := handler.(interface {
				BenchmarksReportPage(string, int) (any, error)
			})
			if !ok {
				return Response{Error: "unsupported"}
			}
			data, err = h.BenchmarksReportPage(request.Alias, page.Offset)
			break
		}
		h, ok := handler.(interface{ BenchmarksRunReport(string) (any, error) })
		if !ok {
			return Response{Error: "unsupported"}
		}
		data, err = h.BenchmarksRunReport(request.Alias)
	default:
		return Response{Error: "unsupported"}
	}
	if err != nil {
		return Response{Error: err.Error()}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Response{Error: err.Error()}
	}
	return Response{OK: true, Overview: raw}
}
