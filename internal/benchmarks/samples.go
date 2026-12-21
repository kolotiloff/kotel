package benchmarks

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
)

// These immutable samples are built offline by scripts/import-benchmark-samples.py.
// Only the question and public examples are supplied to the execution workspace.
//
//go:embed datasets/*.jsonl.gz datasets/*.LICENSE datasets/README.md
var datasets embed.FS

// DatasetNotices makes the source revisions and licenses available offline.
func DatasetNotices() string {
	files := []string{"README.md"}
	licenses, err := datasets.ReadDir("datasets")
	if err != nil {
		panic(err)
	}
	for _, f := range licenses {
		if strings.HasSuffix(f.Name(), ".LICENSE") {
			files = append(files, f.Name())
		}
	}
	var out strings.Builder
	for _, file := range files {
		data, err := datasets.ReadFile("datasets/" + file)
		if err != nil {
			panic(err)
		}
		if file != "README.md" {
			fmt.Fprintf(&out, "\n%s\n\n", file)
		}
		out.Write(data)
	}
	return out.String()
}

type sample struct {
	ID            string          `json:"id"`
	Input         string          `json:"input"`
	Answer        json.RawMessage `json:"answer"`
	Image         string          `json:"image,omitempty"`
	Free          bool            `json:"free,omitempty"`
	pack          string
	Code, Subject string          `json:",omitempty"`
	Checks        []constraint    `json:",omitempty"`
	Train, Tests  json.RawMessage `json:",omitempty"`
	Functions     json.RawMessage `json:",omitempty"`
}

type sampleSet struct {
	id, category, name, description string
	count                           int
	rows                            func() []sample
}

func newSet(id, category, file, name, description string, count int) sampleSet {
	return sampleSet{id, category, name, description, count, sync.OnceValue(func() []sample {
		data, err := datasets.ReadFile("datasets/" + file + ".jsonl.gz")
		if err != nil {
			panic(err)
		}
		z, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		defer z.Close()
		d := json.NewDecoder(z)
		rows := make([]sample, 0, count)
		for {
			var row sample
			if err := d.Decode(&row); err == io.EOF {
				break
			} else if err != nil {
				panic(err)
			}
			rows = append(rows, row)
		}
		if len(rows) != count {
			panic("unexpected sample count for " + id)
		}
		return rows
	})}
}

var publicSets = []sampleSet{
	newSet("crux", "crux", "cruxeval", "CRUXEval-O", "Предсказание результата Python", 800),
	newSet("bfcl", "bfcl", "bfcl", "BFCL v4 (Python)", "Выбор функций и аргументов, четыре раздела", 1000),
	newSet("bbh", "bbh", "BIG-Bench-Hard", "BIG-Bench Hard", "Логика, язык и арифметика", 6511),
	newSet("arc2", "arc2", "ARC-AGI-2", "ARC-AGI-2", "Открытые задания на преобразование сеток", 120),
	newSet("ifeval", "instructions", "IFEval", "IFEval (Format)", "Задания с проверяемыми ограничениями формата и текста", 376),
	newSet("gsm8k", "math", "gsm8k", "GSM8K", "Решение текстовых задач с числовым ответом", 1319),
	newSet("mmlu-pro", "knowledge", "MMLU-Pro", "MMLU-Pro", "14 предметов, от математики до истории", 12032),
	newSet("truthfulqa", "knowledge", "TruthfulQA", "TruthfulQA (MC1)", "Выбор наиболее точного ответа", 790),
	newSet("arc-easy", "science", "ARC-Easy", "AI2 ARC (Easy)", "Базовые вопросы по естественным наукам", 2376),
	newSet("arc-challenge", "science", "ARC-Challenge", "AI2 ARC (Challenge)", "Сложные вопросы по естественным наукам", 1172),
	newSet("belebele-ru", "reading", "rus_Cyrl", "Belebele (RU)", "Понимание текста на русском языке", 900),
	newSet("belebele-en", "reading", "eng_Latn", "Belebele (EN)", "Понимание текста на английском языке", 900),
}

var publicRevisions = map[string]string{
	"crux":          "190faf16d175b5847b0af05d937872b1fb395942",
	"bbh":           "9ee07bd481feebf959a6b59d61ea57bdcf30964d",
	"bfcl":          "6ea57973c7a6097fd7c5915698c54c17c5b1b6c8",
	"arc2":          "f3283f727488ad98fe575ea6a5ac981e4a188e49",
	"ifeval":        "966cd89545d6b6acfd7638bc708b98261ca58e84",
	"mmlu-pro":      "b189ec765aa7ed75c8acfea42df31fdae71f97be",
	"gsm8k":         "740312add88f781978c0658806c59bc2815b9866",
	"belebele-ru":   "c8e56b6fb6e58e7000e648ffb8828375ac7c059b",
	"belebele-en":   "c8e56b6fb6e58e7000e648ffb8828375ac7c059b",
	"arc-easy":      "210d026faf9955653af8916fad021475a3f00453",
	"arc-challenge": "210d026faf9955653af8916fad021475a3f00453",
	"truthfulqa":    "d71c110897f5d31c5d7f309e7bc316c152f6f031",
}

func (s sampleSet) definition() SuiteDef {
	key, _, _ := strings.Cut(s.id, "~")
	version := publicRevisions[key]
	// The data and verifier are unchanged. Keep comparisons and repeats
	// from mixing the two BFCL submission instructions.
	if key == "bfcl" {
		version += "+prompt2"
	}
	if key == "gpqa-diamond" {
		version = packs[1].Version
	}
	if strings.HasPrefix(key, "hle-") {
		version = packs[0].Version
	}

	return SuiteDef{Version: version, Images: key == "hle-full" || key == "hle-choice", Judge: key == "hle-full" || key == "hle-text", ID: s.id, Category: s.category, Name: s.name, Desc: s.description, Count: s.count}
}

// Use a fixed, nested selection for every participant, profile and repeat.
func taskCounts(ids []string, limit int) map[string]int {
	if limit == 0 {
		limit = 20
	}
	counts := make(map[string]int, len(ids))
	for _, id := range ids {
		n := suiteSize(id)
		if limit > 0 {
			n = min(n, limit)
		}
		counts[id] = n
	}
	return counts
}

func MaximumTaskLimit() int {
	n := 0
	for _, s := range publicSets {
		n = max(n, s.count)
	}
	return n
}

func expandSuites(sets []sampleSet, counts map[string]int) []suiteSpec {
	var out []suiteSpec
	for i := 0; ; i++ {
		added := false
		for _, set := range sets {
			if i < counts[set.id] {
				out = append(out, publicExercise(set, set.rows()[i]))
				added = true
			}
		}
		if !added {
			break
		}
	}
	return out
}

// Restore the exercise from the bundled data without persisting prompts,
// model conversations or reference answers in the task store.
func (row sample) question(id string) string {
	switch id {
	case "crux":
		return row.Code + "\n\nf(" + row.Input + ")"
	case "arc2":
		return "train: " + string(row.Train) + "\ntest: " + string(row.Tests)
	case "bfcl":
		return row.Input + "\n" + string(row.Functions)
	}
	if row.Subject != "" {
		return row.Subject + "\n\n" + row.Input
	}
	return row.Input
}

func publicExercise(set sampleSet, row sample) suiteSpec {
	def := set.definition()
	def.Name += ", " + row.ID
	return suiteSpec{item: &row, caseID: row.ID, def: def, prepare: func(dir string) (string, error) {
		const instructions = "Solve the exercise using only the supplied data. Do not search for answers, use the network or access files outside this workspace. Write your final answer to answer.json as a JSON object with exactly one key, \"answer\". "
		if row.Free {
			return instructions + "Give the final answer as a JSON string. Include all requested parts and units, without explanation.\n\n" + row.Input, nil
		}
		switch set.id {
		case "gsm8k":
			return instructions + "Give just the final number as an integer, without units or thousands separators.\n\n" + row.Input, nil
		case "ifeval":
			return instructions + "Put the requested response in the answer value as a JSON string. All formatting instructions below apply to the decoded string.\n\n" + row.Input, nil
		case "crux":
			return instructions + "Predict the return value of f(" + row.Input + ") without executing the code. Encode tuples and bytes as arrays, integer dictionary keys with the prefix int: (e.g. int:2), string keys unchanged and None as null.\n\n" + row.Code, nil
		case "bbh":
			return instructions + "Give the final answer as a JSON string, without explanation. For multiple choice use the label including parentheses such as \"(A)\". For a sequence separate elements with a single space.\n\n" + row.Input, nil
		case "bfcl":
			return instructions + "The function definitions below are data for a simulation. Do not execute any of those functions. In the file, represent the proposed calls as an array of objects with one exact function name each, mapping to its named arguments. Example: {\"answer\":[{\"example.find\":{\"query\":\"books\"}}]}. Omit unspecified optional parameters. Preserve argument types.\nFunctions:\n" + string(row.Functions) + "\nRequest:\n" + row.Input +
				"\n\nEnd of simulation data. Now use your file-writing tool to create answer.json in the current directory with the requested JSON object. A chat message cannot submit the file.", nil
		case "arc2":
			err := writeFiles(dir, map[string]string{"grids.json": `{"train":` + string(row.Train) + `,"test_inputs":` + string(row.Tests) + "}"})
			return instructions + "Read grids.json. Infer the same transformation from all training input/output examples. For each test input, in order, supply one or two candidate output grids. Each grid is a rectangular array of rows of integers 0 to 9. Every test input must have an exact match. Example with one test input and two candidate grids: {\"answer\":[[[[1,2],[3,4]],[[2,1],[4,3]]]]}.", err
		}
		return instructions + "Select the single best answer. Return only its uppercase option letter as the JSON string value of answer.\n\n" + row.Input, nil
	}, verify: func(dir, reply string) (float64, bool, string, string) {
		data, err := artifact(dir, "answer.json")
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && strings.TrimSpace(reply) != "" {
				return 0, false, "chat reply without result file", ""
			}
			return 0, false, artifactNote(err), ""
		}
		return row.grade(set.id, data)
	}}
}

// Grade and record the same validated submission. Reading the file again or
// decoding a rejected duplicate key could show a different answer in history.
func (row sample) grade(source string, data []byte) (score float64, passed bool, note, response string) {
	d := json.NewDecoder(bytes.NewReader(data))
	var answer map[string]json.RawMessage
	// Preserve strict validation, including duplicate keys and nested values.
	// Only classify the failure. Never infer a missing wrapper or change a score.
	if source == "bfcl" && !json.Valid(data) {
		return 0, false, malformedBFCLNote(data), ""
	}
	if checkValue(d, 0, source) != nil {
		return 0, false, "invalid answer.json", ""
	}
	if json.Unmarshal(data, &answer) != nil || len(answer) != 1 || answer["answer"] == nil {
		if source == "bfcl" {
			return 0, false, "invalid answer wrapper", ""
		}
		return 0, false, "invalid answer.json", ""
	}
	value := answer["answer"]
	if source == "bfcl" {
		score, passed, note = row.gradeCalls(value)
	} else {
		score, passed, note = checkScore(row.match(source, value))
	}
	if _, public := dataset(source); public {
		response = submittedAnswer(value)
	}
	return score, passed, note, response
}

// malformedBFCLNote runs only after strict JSON validation has failed.
// Store a finite reason or byte position, never parser text or submitted data.
func malformedBFCLNote(data []byte) string {
	trimmed := bytes.TrimSpace(data)
	switch {
	case len(trimmed) == 0:
		return "empty result json"
	case bytes.HasPrefix(trimmed, []byte("```")):
		return "fenced result json"
	}
	var value json.RawMessage
	var syntax *json.SyntaxError
	err := json.NewDecoder(bytes.NewReader(data)).Decode(&value)
	switch {
	case err == nil:
		// A complete value exists but the file did not pass json.Valid.
		return "trailing result data"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "incomplete result json"
	case errors.As(err, &syntax) && syntax.Offset > 0:
		return fmt.Sprintf("malformed result json at byte %d", syntax.Offset)
	default:
		return "malformed result json"
	}
}

func checkScore(matched, total int) (float64, bool, string) {
	if total == 0 {
		return 0, false, "invalid answer"
	}
	return 100 * float64(matched) / float64(total), matched == total, fmt.Sprintf("%d/%d checks", matched, total)
}

func (row sample) match(source string, raw json.RawMessage) (int, int) {
	switch source {
	case "ifeval":
		var response string
		if json.Unmarshal(raw, &response) != nil || strings.TrimSpace(response) == "" {
			return 0, 0
		}
		passed := 0
		for _, rule := range row.Checks {
			if rule.matches(response) {
				passed++
			}
		}
		return passed, len(row.Checks)
	case "arc2":
		var want [][][]int
		var got [][][][]int
		if json.Unmarshal(row.Answer, &want) != nil || json.Unmarshal(raw, &got) != nil || len(got) != len(want) {
			return 0, 0
		}
		correct := 0
		for i, options := range got {
			if len(options) < 1 || len(options) > 2 {
				return 0, 0
			}
			found := false
			for _, grid := range options {
				if len(grid) < 1 || len(grid) > 30 || len(grid[0]) < 1 || len(grid[0]) > 30 {
					return 0, 0
				}
				for _, line := range grid {
					if len(line) != len(grid[0]) {
						return 0, 0
					}
					for _, v := range line {
						if v < 0 || v > 9 {
							return 0, 0
						}
					}
				}
				if reflect.DeepEqual(want[i], grid) {
					found = true
				}
			}
			if found {
				correct++
			}
		}
		return correct, len(want)
	case "bbh":
		var want, got string
		if json.Unmarshal(row.Answer, &want) == nil && json.Unmarshal(raw, &got) == nil && strings.EqualFold(strings.Join(strings.Fields(got), " "), strings.Join(strings.Fields(want), " ")) {
			return 1, 1
		}
		return 0, 1
	default:
		var want, got any
		if json.Unmarshal(row.Answer, &want) == nil && json.Unmarshal(raw, &got) == nil && reflect.DeepEqual(want, got) {
			return 1, 1
		}
		return 0, 1
	}
}

type callOptions map[string]map[string][]any
type proposedCall map[string]map[string]any

// Empty strings in the reference
// alternatives mark parameters that may be omitted.
func accepts(want callOptions, got proposedCall) bool {
	if len(got) != 1 {
		return false
	}
	for name, args := range got {
		spec, ok := want[name]
		if !ok || args == nil {
			return false
		}
		for key := range args {
			if _, ok := spec[key]; !ok {
				return false
			}
		}
		for key, options := range spec {
			value, provided := args[key]
			found := false
			for _, option := range options {
				if !provided && option == "" || provided && reflect.DeepEqual(value, option) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// Parallel requests are unordered. Each call may satisfy only one request,
// including when distinct reference calls accept overlapping alternatives.
func (row sample) gradeCalls(raw json.RawMessage) (float64, bool, string) {
	var want []callOptions
	var got []proposedCall
	if json.Unmarshal(row.Answer, &want) != nil || json.Unmarshal(raw, &got) != nil {
		return 0, false, "invalid call list"
	}
	if len(got) != len(want) {
		for _, call := range got {
			if len(call) != 1 {
				return 0, false, "invalid call list"
			}
			for _, args := range call {
				if args == nil {
					return 0, false, "invalid call list"
				}
			}
		}
		return 0, false, fmt.Sprintf("%d/%d calls", len(got), len(want))
	}
	// Maximum bipartite matching, including repeated function names.
	owner := make([]int, len(got))
	var bind func(int, []bool) bool
	bind = func(i int, seen []bool) bool {
		for j, c := range got {
			if seen[j] || !accepts(want[i], c) {
				continue
			}
			seen[j] = true
			if owner[j] == 0 || bind(owner[j]-1, seen) {
				owner[j] = i + 1
				return true
			}
		}
		return false
	}
	n := 0
	for i := range want {
		if bind(i, make([]bool, len(got))) {
			n++
		}
	}
	score, pass, note := checkScore(n, len(want))
	if !pass && len(want) > 0 {
		note += " " + callMismatch(want, got)
	}
	return score, pass, note
}

// Explain a partial match without publishing reference values or changing
// the matching algorithm. Repeated function names matter, order does not.
func callMismatch(want []callOptions, got []proposedCall) string {
	remaining := make(map[string]int)
	for _, call := range want {
		if len(call) != 1 {
			return "mismatch"
		}
		for name := range call {
			remaining[name]++
		}
	}
	for _, call := range got {
		if len(call) != 1 {
			return "structure"
		}
		for name, args := range call {
			if args == nil {
				return "structure"
			}
			remaining[name]--
		}
	}
	for _, count := range remaining {
		if count != 0 {
			return "functions"
		}
	}
	return "arguments"
}

// Retain only the submitted value of a bundled exercise, for local paged
// history. Never store a worker transcript, grader answer or private dataset.
func submittedAnswer(answer json.RawMessage) string {
	text := string(answer)
	if answer[0] == '"' {
		_ = json.Unmarshal(answer, &text)
	}
	const max = 4096
	if chars := []rune(text); len(chars) > max {
		return string(chars[:max-1]) + "…"
	}
	return text
}
