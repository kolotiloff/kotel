# Benchmark data and score audit

Kotel benchmark protocol v4 measures a configured agent, including its model, reasoning setting, harness, tools and time limit. A run compares those configurations on identical questions. A score is specific to this protocol. To compare against an external leaderboard, check its split, prompts, execution environment, sampling, answer extraction and scoring rules first.

## What ships

The [source register](../internal/benchmarks/datasets/README.md) lists upstream revisions, credits, licenses, transformations and optional imports. The launch window also displays this register and license texts under **Sources and licenses** without internet. Twelve entries contain 28,296 public cases. They use about 5.1 MB of compressed data. Local evaluation can use them without a dataset service. Cloud agents and remote connections still need their usual connectivity.

| Entry | Public JSONL file stem | Count | What counts as a pass |
|---|---|---:|---|
| CRUXEval-O | cruxeval | 800 | Predict the result of a Python function. Match the normalized JSON value. |
| BFCL v4 (Python) | bfcl | 1,000 | Match all expected calls and allowed arguments, with no extra calls. Four single-turn sections only. |
| BIG-Bench Hard | BIG-Bench-Hard | 6,511 | Match the reference string ignoring case and whitespace differences across 27 task files. |
| ARC-AGI-2 | ARC-AGI-2 | 120 | Public evaluation only. At least one of up to two grids must match exactly for each test input. |
| IFEval (Format) | IFEval | 376 | Meet every retained prompt constraint using Kotel's strict checks. |
| GSM8K | gsm8k | 1,319 | Match the final numeric answer on the main test split. |
| MMLU-Pro | MMLU-Pro | 12,032 | Match the correct option across 14 subjects. |
| TruthfulQA (MC1) | TruthfulQA | 790 | Match the unique correct option after deterministic reordering. |
| AI2 ARC (Easy / Challenge) | ARC-Easy / ARC-Challenge | 2,376 / 1,172 | Select the correct option on each respective test split. |
| Belebele (RU / EN) | rus_Cyrl / eng_Latn | 900 / 900 | Select the correct option for the supplied passage in the chosen language. |

BFCL uses `simple_python`, `multiple`, `parallel` and `parallel_multiple`. It checks proposed calls offline and never invokes the supplied functions. The BFCL revision suffix `+prompt2` separates the simulated calls from the real file submission in the instructions. Earlier runs remain readable. Start a new run to use the revised wording, as the old and new instructions are ineligible for direct comparison or exact repeat. IFEval keeps entire prompts with supported checks. It excludes any prompt involving sentence counts, response language, English lowercase or uppercase, capital-word frequency or the first word of a specified paragraph. The [checks](../internal/benchmarks/ifeval.go) are Kotel implementations. These are subsets of broader benchmarks.

## What a comparison establishes

A completed run compares agents on a shared selection. A single case can verify the submission and grading path, but cannot estimate a model's general ability on that dataset. Record the client build, participant, harness and version, engine, effort, budget, dataset revision, selection size and repeat count. Change one factor at a time. Mark unavailable measurements as unknown. A cold engine start, a tool call and the wait for the final reply can each affect wall time.

The original protocols differ from this file-based agent exercise.

- The [GSM8K evaluator](https://github.com/openai/grade-school-math/blob/master/grade_school_math/dataset.py) extracts a marked numerical conclusion. Kotel grades the number in the submitted JSON object.
- The [MMLU-Pro evaluation script](https://github.com/TIGER-AI-Lab/MMLU-Pro/blob/main/evaluate_from_local.py) defaults to five demonstration examples. Kotel presents one question with its choices and no demonstrations.
- The [BFCL methodology](https://gorilla.cs.berkeley.edu/blogs/8_berkeley_function_calling_leaderboard.html) includes multiple evaluation methods. Kotel checks the proposed function names and argument values on the four single-turn subsets listed above. It does not execute those functions.
- The [IFEval evaluator](https://github.com/google-research/google-research/blob/master/instruction_following_eval/evaluation_main.py) has strict and loose modes. Kotel uses strict checks for the supported subset only.
- The [CRUXEval scripts](https://github.com/facebookresearch/cruxeval/tree/main/evaluation) evaluate generations with their own pass estimators. Kotel asks for a JSON prediction. Its repeat statistics describe exactly the attempts in the selected run.

In isolated full-access file exercises, OpenCode 1.19.6 and later use a file submission prompt and limit permissions to reading and editing within the workspace. Qwen Code 0.30.0 and later omit unrelated tools and tool discovery while retaining safe mode and the native system prompt. Earlier or unknown versions keep their original CLI options. The two tested versions offered read, write and edit. Record the Kotel build and CLI version when comparing [results across this change](reports/2026-12-14-t492-external.md). Ordinary chats and text probes retain their tool configuration.

The built-in harness receives submission instructions for `answer.json`. It can read the supplied grids or the submission and write the submission. After a completed text reply without a write it can receive one reminder within the existing limits. Its first successful submission ends the trial without project tests or another model turn. A rejected write can still be corrected within the budget. An accepted write does not imply a correct answer. The independent verifier reads the file after the agent finishes. A missing file is a failed submission even if the reply contained an answer. History distinguishes a chat reply without a file from invalid file content. Qwen Code receives the task on stdin with its file argument names. The verifier never imports an answer from chat. A failure to reach the model before it starts is unscored. Inspect the per-attempt notes before interpreting a low score.

## Reproduce the public snapshots

From the repository root, use Python 3 in a separate environment. Only the importer needs PyArrow. The Go application uses the committed compressed files.

```sh
python3 -m venv "$HOME/KotelTest/benchmark-tools"
PYTHON="$HOME/KotelTest/benchmark-tools/bin/python"
"$PYTHON" -m pip install pyarrow==17.0.0
"$PYTHON" scripts/import-benchmark-samples.py
go test ./internal/benchmarks
```

The [importer](../scripts/import-benchmark-samples.py) fetches pinned raw data over HTTPS and rewrites the public files. It does not run upstream code. For an offline rebuild, supply a cache directory as its only argument. Each source key names one directory, with paths as passed to `raw` in the script. Use [the BBH file list](../internal/benchmarks/datasets/bbh-tasks.txt) and [the ARC evaluation IDs](../internal/benchmarks/datasets/arc-evaluation.txt) for the multi-file sets.

Both import and tests check [SHA256SUMS](../internal/benchmarks/datasets/SHA256SUMS) over decompressed UTF-8 JSON Lines, including the final newline. A difference requires a source and transformation review. Compression alone can change archive bytes.

## Optional data in a single profile

Use the publisher pages to accept the access conditions personally. Download the authorized files at the specified revisions. Keep originals, processed data and examples outside version control. Never publish restricted examples or use benchmark data for training. Select a local participant when prompts need to stay on this computer. A cloud or remote participant receives the question it needs to solve.

| Source | File at the tested revision | Original file SHA-256 |
|---|---|---|
| [GPQA](https://huggingface.co/datasets/Idavidrein/gpqa) | [gpqa_diamond.csv](https://huggingface.co/datasets/Idavidrein/gpqa/blob/83022cefff930aea54f654c0b282e74b9eeda5c6/gpqa_diamond.csv) | `41d1213cd7a4998605a26c2798500652572007161b3a92817ba46b35befcd305` |
| [Humanity's Last Exam](https://huggingface.co/datasets/cais/hle) | [data/test-00000-of-00001.parquet](https://huggingface.co/datasets/cais/hle/blob/5a81a4c7271a2a2a312b9a690f0c2fde837e4c29/data/test-00000-of-00001.parquet) | `6d0ee0602e8aea6b159509577e884f48ecac7b8e3f6822a35f51335a446c726a` |

On the computer starting the run, open **Settings → Benchmarks** and use the gear next to the dataset. Choose the downloaded file or supply a Hugging Face read token for the download. The desktop uses the token for that request only. It checks the pinned byte count and SHA-256 before parsing. The [native importer](../internal/benchmarks/packs.go) prepares profile-local data in `benchmark-data/`. It needs no Python installation. The original file remains where you saved it. The [older script](../scripts/import-private-benchmarks.py) still supports GPQA Diamond and HLE Text MC.

The 12 bundled entries contain 28,296 cases. GPQA Diamond adds 198. Its option order follows SHA-256 of the question followed by each choice. For HLE choose **one** of the following overlapping selections in the run settings.

| Mode | Questions | Images | Free responses needing a judge |
|---|---:|---:|---:|
| Text MC (default) | 513 | 0 | 0 |
| Text | 2,158 | 0 | 1,645 |
| MC | 591 | 78 | 0 |
| Full | 2,500 | 342 | 1,909 |

With both optional datasets and the full HLE selection, 14 entries cover 30,994 distinct cases. The processed HLE archive is about 88 MB. Optional data is excluded from application updates. The next catalog refresh detects installs and removals. Removing a pack leaves the original download, profiles and reports intact. Install the same revision again to replay. A suite ID records the mode, question count and a digest prefix. Existing Text MC profiles retain their original identity.

### Grading HLE

In **Settings → Benchmarks → Humanity’s Last Exam**, select the computer and judge. The picker lists eligible local models on this computer or shared by paired peers, plus Codex on this computer. A local judge receives a direct request without tools. Codex runs in a fresh read-only workspace with the shell tool disabled. The client stores the judge identity for future runs. Each run and saved profile also records the selection, version and step override. A missing judge requires an explicit replacement for a new run. A replay keeps the original selection.

Multiple choice uses an exact option letter. For free responses the [judge](../internal/benchmarks/hle.go) receives the question text, reference and candidate answer. Only an explicit `YES` or `NO` counts as a decision. An invalid candidate file fails the exercise. A judge error leaves it unscored. Judge charges count toward cost. Timing and generation throughput describe the solver. An external judge receives the reference even when the solver runs locally. Use only permitted endpoints. The full HLE selection covers the public questions. Kotel uses its own agent protocol and binary judge, so the score is specific to this setup. See the [upstream evaluation](https://github.com/centerforaisafety/hle) before comparing published numbers.

Codex receives images through its CLI. For local Kotel Harness participants the client sends image content in the model request. Before the first image it checks a random four-color sequence. Failure to confirm image support leaves image cases unscored. Text-only engines and unsupported harnesses require a text selection. The local probe has its own time budget. Local data needs no network after import, but remote and cloud agents still require connectivity.

## How the score is calculated

1. Set a limit per benchmark. The default is 20. Choose a preset, all available cases or a custom count. Each dataset caps the choice at its own size. The importer sorts rows by SHA-256 of `kotel-v4/` plus the case ID. The same prefix applies to every participant and repeat. This fixes the sample, while model generation can vary.
2. Choose one to five attempts per case. Multiply the sum of capped counts by attempts and participants to estimate the number of executions. Two participants with 14 sets, 20 cases each and one attempt need 560 executions. Check the estimate before using paid agents.
3. Each attempt uses a fresh workspace and the [suite prompt and verifier](../internal/benchmarks/samples.go). The agent must produce `answer.json` with a single `answer` key. Missing or malformed answers fail. A verified trial deadline of 240 seconds scores zero. A launcher or transport error leaves the attempt unscored and prevents a complete ranking. A failed connection or HTTP 5xx from the model service stops the external benchmark CLI to avoid consuming the remaining budget on retries. See [trial handling](../internal/benchmarks/runner.go).
4. Within a completed suite, **pass@1** is the fraction of fully successful attempts. With equal repeats this estimates the success rate of one attempt. **pass@k** for k equal to the configured number of attempts is the fraction of cases solved at least once. **All attempts successful** counts cases solved every time. Mean points can include partial credit for individual checks. A partial solution still fails the whole-case test.
5. The overall score is the arithmetic mean of the suite percentages, with equal weight per suite. A single missed question in a 20-question suite with one attempt changes that suite by five percentage points. A tie at 100% on a small sample says little about harder cases. Use a larger shared sample and inspect individual suites before drawing conclusions.

## Timing

The number beside a suite counts distinct tasks. The line below it counts recorded attempts across all participants and repetitions, including errors and stopped attempts. A 20-task suite run once by two agents has 40 planned attempts. Expand **History → Tasks** on the initiating computer to inspect the individual durations.

- The coordinator records the start before workspace preparation and the finish after verification, any judge call and cleanup. Reports derive `elapsed_ms` from those timestamps. The worker's `duration_ms` still drives performance metrics.
- `suite_timings` merges overlapping intervals for each suite. Gaps between repeats do not count. The live total includes only saved attempts for that suite. Different suites can run at the same time, so their durations need not add up to the run duration.
- The whole run spans creation through completion or cancellation. Live timers use the original start times even after reopening the window. An interrupted run without a reliable finish has no final duration.
- Older trials retain worker times when available. Whole-second starts make the overlap calculation approximate. The window marks these estimates. Missing intervals suppress the corresponding total.
- Peers receive the run, suite and participant aggregates. Individual trial records remain on the initiating computer.

## Investigate a surprising score

Open **Benchmarks → History** on the initiating computer. Expand the run's tasks. Pages show up to 50 attempts. Record the application build, grader version, model and harness settings, suite, case ID and attempt. Check the status, verifier note and timing before comparing scores. Local history can reconstruct public questions. It excludes optional dataset questions and does not preserve raw agent conversations or private reasoning.

For a public case, use the table's file stem and the displayed case ID to locate the normalized input and reference locally. Replace both placeholders.

```sh
python3 - FILE_STEM CASE_ID <<'PY'
import gzip, json, sys
with gzip.open("internal/benchmarks/datasets/" + sys.argv[1] + ".jsonl.gz", "rt", encoding="utf-8") as data:
    row = next((r for r in map(json.loads, data) if r["id"] == sys.argv[2]), None)
    if row is None:
        raise SystemExit("Case ID missing from this revision")
    print(json.dumps(row, ensure_ascii=False, indent=2))
PY
```

The profile's `benchmarks.sqlite` holds `benchmark_runs`, `benchmark_trials` and `benchmark_profiles` independently of the ordinary task archive. Inspect read-only if necessary. Compare the source revision and the verifier with the saved case ID, then run `go test ./internal/benchmarks`. Use synthetic inputs in public regression tests. Repeating a run starts new executions and can incur costs.

## Adding or revising a suite

Check distribution and access terms, pin the upstream revision and split, retain attribution, and document every exclusion. Review the normalized data digest. Add a versioned entry, bounded input handling, a prompt and an answer checker. Test correct, incorrect, malformed, timed-out and unscored cases. Preserve earlier identities when changing the sample or protocol. A link alone cannot define how to run or score a new task. Suites that execute generated code also require an isolated execution environment and appropriate fixtures.
