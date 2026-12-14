"""Install an authorized local GPQA Diamond CSV or HLE parquet file for a Kotel profile.

Only HLE import needs pyarrow. Nothing is uploaded or added to the binary.
"""
import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import re
import tempfile


def digest(text):
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def gpqa(path):
    with path.open(encoding="utf-8-sig", newline="") as f:
        for x in csv.DictReader(f):
            question = x["Question"].strip()
            correct = x["Correct Answer"].strip()
            choices = [correct] + [x[f"Incorrect Answer {i}"].strip() for i in range(1, 4)]
            if not question or not all(choices) or choices.count(correct) != 1:
                raise ValueError("Invalid GPQA question or choices")
            choices.sort(key=lambda v: digest(question + v))
            answer = "ABCD"[choices.index(correct)]
            options = "\n".join(f"{letter}. {value}" for letter, value in zip("ABCD", choices))
            yield dict(id=digest(question)[:16], input=question + "\n\n" + options, answer=answer)


def hle(path):
    import pyarrow.parquet as pq
    for batch in pq.ParquetFile(path).iter_batches(batch_size=32, columns=[
            "id", "question", "answer", "answer_type", "image"]):
        for x in batch.to_pylist():
            if x["image"] or x["answer_type"] != "multipleChoice":
                continue
            answer = x["answer"].strip()
            if not re.fullmatch("[A-Z]", answer):
                continue
            yield dict(id=str(x["id"]), input=x["question"].strip(), answer=answer)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("set", choices=["gpqa-diamond", "hle-mc"])
    parser.add_argument("file", type=Path)
    parser.add_argument("profile", type=Path, help="Kotel data root outside the source tree")
    args = parser.parse_args()
    profile = args.profile.resolve()
    if Path(__file__).resolve().parents[1] in [profile, *profile.parents]:
        parser.error("Private datasets must stay outside the source tree")
    rows = list((gpqa if args.set == "gpqa-diamond" else hle)(args.file))
    if not (0 < len(rows) <= 3000) or len({x["id"] for x in rows}) != len(rows):
        parser.error("Invalid or duplicate examples")
    if args.set == "gpqa-diamond" and len(rows) != 198:
        parser.error("Expected the 198-question Diamond split")
    rows.sort(key=lambda x: digest("kotel-v4/" + x["id"]))
    dest = profile / "benchmark-data"
    dest.mkdir(mode=0o700, parents=True, exist_ok=True)
    file = dest / (args.set + ".json")
    data = json.dumps(rows, ensure_ascii=False, separators=(",", ":")).encode()
    if file.exists() and file.read_bytes() != data:
        parser.error("A different revision is already installed in this profile")
    with tempfile.NamedTemporaryFile(dir=dest, delete=False) as f:
        f.write(data)
    os.replace(f.name, file)
    print(f"{args.set}: {len(rows)} tasks installed")


if __name__ == "__main__":
    main()
