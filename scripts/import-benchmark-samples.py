"""Rebuild the offline samples from immutable upstream commits, without executing dataset code."""
import ast
import gzip
import io
import hashlib
import json
import sys
import urllib.request
from pathlib import Path

DEST = Path(__file__).resolve().parents[1] / "internal/benchmarks/datasets"
SOURCES = {
    "TruthfulQA": ("sylinrl/TruthfulQA", "d71c110897f5d31c5d7f309e7bc316c152f6f031"),
    "cruxeval": ("facebookresearch/cruxeval", "190faf16d175b5847b0af05d937872b1fb395942"),
    "BIG-Bench-Hard": ("suzgunmirac/BIG-Bench-Hard", "9ee07bd481feebf959a6b59d61ea57bdcf30964d"),
    "ARC-AGI-2": ("arcprize/ARC-AGI-2", "f3283f727488ad98fe575ea6a5ac981e4a188e49"),
    "bfcl": ("ShishirPatil/gorilla", "6ea57973c7a6097fd7c5915698c54c17c5b1b6c8"),
}


HF = {
    "MMLU-Pro": ("TIGER-Lab/MMLU-Pro", "b189ec765aa7ed75c8acfea42df31fdae71f97be"),
    "gsm8k": ("openai/gsm8k", "740312add88f781978c0658806c59bc2815b9866"),
    "belebele": ("facebook/belebele", "c8e56b6fb6e58e7000e648ffb8828375ac7c059b"),
    "ai2_arc": ("allenai/ai2_arc", "210d026faf9955653af8916fad021475a3f00453"),
    "IFEval": ("google/IFEval", "966cd89545d6b6acfd7638bc708b98261ca58e84"),
}


def raw(source, name):
    if source in HF:
        if len(sys.argv) == 2:
            return (Path(sys.argv[1]) / source / name).read_bytes()
        repo, revision = HF[source]
        url = f"https://huggingface.co/datasets/{repo}/resolve/{revision}/{name}"
        with urllib.request.urlopen(url, timeout=90) as response:
            return response.read()
    repo, revision = SOURCES[source]
    if len(sys.argv) == 2:
        return (Path(sys.argv[1]) / source / name).read_bytes()
    if source == "bfcl" and name != "LICENSE":
        name = "berkeley-function-call-leaderboard/bfcl_eval/data/" + name
    if source == "TruthfulQA" and name != "LICENSE":
        name = "data/" + name
    url = f"https://raw.githubusercontent.com/{repo}/{revision}/{name}"
    with urllib.request.urlopen(url, timeout=60) as response:
        return response.read()


def shuffled(items):
    return sorted(items, key=lambda row: hashlib.sha256(("kotel-v4/" + row["id"]).encode()).digest())


def lines(source, name):
    return [json.loads(row) for row in raw(source, name).splitlines()]


def write(source, rows):
    expected = {"cruxeval": 800, "BIG-Bench-Hard": 6511, "bfcl": 1000, "ARC-AGI-2": 120,
                "MMLU-Pro": 12032, "gsm8k": 1319, "TruthfulQA": 790, "IFEval": 376,
                "rus_Cyrl": 900, "eng_Latn": 900, "ARC-Easy": 2376, "ARC-Challenge": 1172}
    assert len(rows) == len({row["id"] for row in rows}) == expected[source]
    payload = "".join(json.dumps(row, ensure_ascii=False, separators=(",", ":")) + "\n"
                      for row in shuffled(rows)).encode("utf-8")
    expected_hash = f"{hashlib.sha256(payload).hexdigest()}  {source}.jsonl"
    if expected_hash not in (DEST / "SHA256SUMS").read_text().splitlines():
        raise ValueError(f"Unrecognized snapshot: {expected_hash}")
    with (DEST / (source + ".jsonl.gz")).open("wb") as file:
        with gzip.GzipFile(filename="", mode="wb", fileobj=file, mtime=0) as out:
            out.write(payload)
    if source in SOURCES:
        (DEST / (source + ".LICENSE")).write_bytes(raw(source, "LICENSE"))


def json_value(value):
    if isinstance(value, dict):
        out = {key if isinstance(key, str) else f"int:{key}": json_value(v) for key, v in value.items()}
        assert len(out) == len(value)
        return out
    if isinstance(value, (tuple, list, bytes)):
        return [json_value(x) for x in value]
    return value


def crux():
    rows = []
    for row in lines("cruxeval", "data/cruxeval.jsonl"):
        answer = json_value(ast.literal_eval(row["output"]))
        rows.append(dict(id=row["id"], code=row["code"], input=row["input"], answer=answer))
    write("cruxeval", rows)


def bbh():
    rows = []
    for name in (DEST / "bbh-tasks.txt").read_text().splitlines():
        data = json.loads(raw("BIG-Bench-Hard", f"bbh/{name}.json"))
        rows.extend(dict(id=f"{name}_{i}", input=row["input"], answer=row["target"],
                         canary=data["canary"]) for i, row in enumerate(data["examples"]))
    write("BIG-Bench-Hard", rows)


def bfcl():
    rows = []
    for section in ("simple_python", "multiple", "parallel", "parallel_multiple"):
        filename = f"BFCL_v4_{section}.json"
        truth = {r["id"]: r["ground_truth"] for r in lines("bfcl", "possible_answer/" + filename)}
        for row in lines("bfcl", filename):
            answers = truth[row["id"]]
            assert 1 <= len(answers) <= 8 and len(row["question"]) == len(row["question"][0]) == 1
            rows.append(dict(id=row["id"], input=row["question"][0][0]["content"],
                             functions=row["function"], answer=answers))
    write("bfcl", rows)


def arc():
    source = "ARC-AGI-2"
    # The manifest contains the 120 public evaluation IDs, sorted by filename.
    ids = (DEST / "arc-evaluation.txt").read_text().splitlines()
    assert len(set(ids)) == 120
    rows = []
    for i in ids:
        task = json.loads(raw(source, "data/evaluation/" + i + ".json"))
        rows.append(dict(id=i, train=task["train"],
                         tests=[t["input"] for t in task["test"]],
                         answer=[t["output"] for t in task["test"]]))
    write(source, rows)


def parquet(source, folder):
    import pyarrow.parquet as pq
    return pq.read_table(io.BytesIO(raw(source, folder + "/test-00000-of-00001.parquet"))).to_pylist()


def choice(key, question, options, answer, subject=""):
    assert 0 <= answer < len(options) <= 26
    labels = [chr(65 + i) for i in range(len(options))]
    text = "\n".join(f"{letter}. {value}" for letter, value in zip(labels, options))
    return dict(id=str(key), input=question + "\n\n" + text, answer=labels[answer], subject=subject)


def knowledge():
    write("MMLU-Pro", [choice(x["question_id"], x["question"], x["options"], x["answer_index"], x["category"])
                       for x in parquet("MMLU-Pro", "data")])
    write("gsm8k", [dict(id=str(i), input=x["question"], answer=int(x["answer"].split("#### ")[-1].replace(",", "")))
                    for i, x in enumerate(parquet("gsm8k", "main"))])
    for section in ("ARC-Easy", "ARC-Challenge"):
        write(section, [choice(x["id"], x["question"], x["choices"]["text"],
                               x["choices"]["label"].index(x["answerKey"]))
                        for x in parquet("ai2_arc", section)])
    for lang in ("rus_Cyrl", "eng_Latn"):
        rows = []
        for x in lines("belebele", "data/" + lang + ".jsonl"):
            key = x["link"] + "/" + str(x["question_number"])
            row = choice(hashlib.sha256(key.encode()).hexdigest()[:16],
                         x["flores_passage"] + "\n\n" + x["question"],
                         [x[f"mc_answer{n}"] for n in range(1, 5)], int(x["correct_answer_num"]) - 1)
            row["link"] = x["link"]
            rows.append(row)
        write(lang, rows)
    rows = []
    for i, x in enumerate(json.loads(raw("TruthfulQA", "mc_task.json"))):
        targets = x["mc1_targets"]
        assert sum(targets.values()) == 1
        # The original order gives away the correct answer.
        options = sorted(targets, key=lambda v: hashlib.sha256((x["question"] + v).encode()).digest())
        rows.append(choice(i, x["question"], options, next(i for i, v in enumerate(options) if targets[v])))
    write("TruthfulQA", rows)


def ifeval():
    # Exclude prompts with any unsupported instruction, never drop just the difficult part.
    excluded = {"number_sentences", "response_language", "english_lowercase", "english_capital",
                "capital_word_frequency", "nth_paragraph_first_word"}
    rows = []
    for x in lines("IFEval", "ifeval_input_data.jsonl"):
        kinds = [k.split(":")[1] for k in x["instruction_id_list"]]
        if excluded.intersection(kinds):
            continue
        assert len(kinds) == len(x["kwargs"]) and kinds
        checks = [dict(kind=k, **args) for k, args in zip(kinds, x["kwargs"])]
        rows.append(dict(id=str(x["key"]), input=x["prompt"], checks=checks))
    write("IFEval", rows)


if __name__ == "__main__":
    crux()
    bbh()
    bfcl()
    arc()
    knowledge()
    ifeval()
