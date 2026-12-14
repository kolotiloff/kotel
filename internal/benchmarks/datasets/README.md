# Offline benchmark datasets

Kotel benchmark protocol v4 uses the following public snapshots. The included license files apply to the respective datasets.

* CRUXEval-O (Meta, MIT), 800 output prediction examples from https://github.com/facebookresearch/cruxeval/tree/190faf16d175b5847b0af05d937872b1fb395942
* BFCL v4 (Gorilla, Apache-2.0), 1,000 single-turn examples in simple_python, multiple, parallel and parallel_multiple from https://github.com/ShishirPatil/gorilla/tree/6ea57973c7a6097fd7c5915698c54c17c5b1b6c8/berkeley-function-call-leaderboard
* BIG-Bench Hard (suzgunmirac, MIT), 6,511 examples from the 27 task files listed in bbh-tasks.txt from https://github.com/suzgunmirac/BIG-Bench-Hard/tree/9ee07bd481feebf959a6b59d61ea57bdcf30964d
* ARC-AGI-2 (ARC Prize, Apache-2.0), 120 public evaluation puzzles listed in arc-evaluation.txt from https://github.com/arcprize/ARC-AGI-2/tree/f3283f727488ad98fe575ea6a5ac981e4a188e49
* IFEval · Format (Google Research, Apache-2.0, see bfcl.LICENSE), 376 of 541 prompts from ifeval_input_data.jsonl at https://huggingface.co/datasets/google/IFEval/tree/966cd89545d6b6acfd7638bc708b98261ca58e84
* GSM8K (OpenAI, MIT), 1,319 main test questions at https://huggingface.co/datasets/openai/gsm8k/tree/740312add88f781978c0658806c59bc2815b9866
* MMLU-Pro (TIGER-Lab, MIT), 12,032 test questions from 14 subjects at https://huggingface.co/datasets/TIGER-Lab/MMLU-Pro/tree/b189ec765aa7ed75c8acfea42df31fdae71f97be
* TruthfulQA · MC1 (Lin, Hilton and Evans, Apache-2.0), 790 entries from data/mc_task.json at https://github.com/sylinrl/TruthfulQA/tree/d71c110897f5d31c5d7f309e7bc316c152f6f031
* AI2 ARC (Allen Institute for AI, CC BY-SA 4.0), test splits Easy (2,376) and Challenge (1,172) at https://huggingface.co/datasets/allenai/ai2_arc/tree/210d026faf9955653af8916fad021475a3f00453
* Belebele (Meta and contributors, CC BY-SA 4.0), 900 Russian and 900 English items in data/rus_Cyrl.jsonl and data/eng_Latn.jsonl at https://huggingface.co/datasets/facebook/belebele/tree/c8e56b6fb6e58e7000e648ffb8828375ac7c059b

Kotel adapted these snapshots for offline testing. scripts/import-benchmark-samples.py converts Python literals to JSON, pairs schemas with acceptable calls, separates hidden output grids, preserves BIG-Bench Hard canaries, selects complete IFEval prompts with supported checks and extracts numeric references for GSM8K. Choice labels are normalized and TruthfulQA choices reordered. Adaptations of AI2 ARC and Belebele remain under CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/). The Belebele rows retain passage source links. The license texts follow in the offline viewer.

## Optional local data

* GPQA Diamond (Rein et al.), 198 questions in gpqa_diamond.csv at https://huggingface.co/datasets/Idavidrein/gpqa/tree/83022cefff930aea54f654c0b282e74b9eeda5c6
* Humanity's Last Exam (CAIS and Scale AI), 2,500 questions including 342 images. The four overlapping modes are Text MC (513), Text (2,158), MC (591) and Full (2,500). Source file data/test-00000-of-00001.parquet at https://huggingface.co/datasets/cais/hle/tree/5a81a4c7271a2a2a312b9a690f0c2fde837e4c29

These two datasets require personal access through the publishers. They are excluded from the distribution. Keep questions and answers out of public reports and training data. A remote or cloud participant receives the selected question. A free-response judge also receives the reference and candidate answer. Choose participants and judges according to the source conditions.

## Selection and scores

Within each set, rows are sorted by SHA-256 of the UTF-8 string "kotel-v4/" followed by the case ID. Each participant sees the same prefix. The Kotel prompt, agent tools, time limits and answer checkers apply. Scores describe this evaluation. Official leaderboards may use different splits and protocols. See docs/BENCHMARKS.md for reproduction and audit steps.
