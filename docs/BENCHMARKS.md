# Benchmark data and score audit

Kotel benchmark protocol v4 measures a configured agent, including its model, reasoning setting, harness, tools and time limit. A run compares those configurations on identical questions. A score is specific to this protocol. To compare against an external leaderboard, check its split, prompts, execution environment, sampling, answer extraction and scoring rules first.

## What ships

The [source register](../internal/benchmarks/datasets/README.md) lists upstream revisions, credits, licenses, transformations and optional imports. The launch window also displays this register and license texts under **Sources and licenses** without internet. Twelve entries contain 28,296 public cases. They use about 5.1 MB of compressed data. Local evaluation can use them without a dataset service. Cloud agents and remote connections still need their usual connectivity.

| Entry | Public JSONL file stem | Count | What counts as a pass |
|---|---|---:|---|
| CRUXEval-O | cruxeval | 800 | Predict the result of a Python function. Match the normalized JSON value. |
| BFCL v4 · Python | bfcl | 1,000 | Match all expected calls and allowed arguments, with no extra calls. Four single-turn sections only. |
| BIG-Bench Hard | BIG-Bench-Hard | 6,511 | Match the reference string ignoring case and whitespace differences across 27 task files. |
| ARC-AGI-2 | ARC-AGI-2 | 120 | Public evaluation only. At least one of up to two grids must match exactly for each test input. |
| IFEval · Format | IFEval | 376 | Meet every retained prompt constraint using Kotel's strict checks. |
| GSM8K | gsm8k | 1,319 | Match the final numeric answer on the main test split. |
| MMLU-Pro | MMLU-Pro | 12,032 | Match the correct option across 14 subjects. |
| TruthfulQA · MC1 | TruthfulQA | 790 | Match the unique correct option after deterministic reordering. |
| AI2 ARC · Easy / Challenge | ARC-Easy / ARC-Challenge | 2,376 / 1,172 | Select the correct option on each respective test split. |
| Belebele · RU / EN | rus_Cyrl / eng_Latn | 900 / 900 | Select the correct option for the supplied passage in the chosen language. |

BFCL uses `simple_python`, `multiple`, `parallel` and `parallel_multiple`. It checks proposed calls offline and never invokes the supplied functions. IFEval keeps entire prompts with supported checks. It excludes any prompt involving sentence counts, response language, English lowercase or uppercase, capital-word frequency or the first word of a specified paragraph. The [checks](../internal/benchmarks/ifeval.go) are Kotel implementations. These are subsets of broader benchmarks.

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

Use [the local importer](../scripts/import-private-benchmarks.py) with the profile root of the computer starting the evaluation. For example, on macOS with the environment above, run either or both commands.

```sh
PROFILE="$HOME/Library/Application Support/AgentMessenger"
"$PYTHON" scripts/import-private-benchmarks.py gpqa-diamond "$HOME/Downloads/gpqa_diamond.csv" "$PROFILE"
"$PYTHON" scripts/import-private-benchmarks.py hle-mc "$HOME/Downloads/test-00000-of-00001.parquet" "$PROFILE"
```

The importer writes only normalized rows to `benchmark-data/` in that profile. The client reads them when the benchmark store opens. If already open, restart the background client when idle. The optional suite ID includes the row count and a content digest prefix. The importer refuses to overwrite a different revision. Preserve the original locally for exact replays.

* GPQA Diamond adds 198 questions. Option order is determined by SHA-256 of the question followed by each choice, as for TruthfulQA.
* HLE · Text MC adds 513 of 2,500 questions. The 1,645 text-only free-response items and 342 items with images are excluded. Kotel checks one option letter and does not implement the [full HLE evaluation and judge](https://github.com/centerforaisafety/hle). Always label this score as a text multiple-choice subset.

Together the 14 entries cover 29,007 cases. The complete HLE download stays separate from the application and the processed profile data.

## How the score is calculated

1. Set a limit per benchmark. The default is 20. Choose a preset, all available cases or a custom count. Each dataset caps the choice at its own size. The importer sorts rows by SHA-256 of `kotel-v4/` plus the case ID. The same prefix applies to every participant and repeat. This fixes the sample, while model generation can vary.
2. Choose one to five attempts per case. Multiply the sum of capped counts by attempts and participants to estimate the number of executions. Two participants with 14 sets, 20 cases each and one attempt need 560 executions. Check the estimate before using paid agents.
3. Each attempt uses a fresh workspace and the [suite prompt and verifier](../internal/benchmarks/samples.go). The agent must produce `answer.json` with a single `answer` key. Missing or malformed answers fail. A verified trial deadline of 240 seconds scores zero. A launcher or transport error leaves the attempt unscored and prevents a complete ranking. See [trial handling](../internal/benchmarks/runner.go).
4. Within a completed suite, **pass@1** is the fraction of fully successful attempts. With equal repeats this estimates the success rate of one attempt. **pass@k** for k equal to the configured number of attempts is the fraction of cases solved at least once. **All attempts successful** counts cases solved every time. Mean points can include partial credit for individual checks. A partial solution still fails the whole-case test.
5. The overall score is the arithmetic mean of the suite percentages, with equal weight per suite. A single missed question in a 20-question suite with one attempt changes that suite by five percentage points. A tie at 100% on a small sample says little about harder cases. Use a larger shared sample and inspect individual suites before drawing conclusions.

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
