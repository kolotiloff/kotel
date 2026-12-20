# T-532 offline review of the T-530 pilot

The Mac ran the tools and Windows served Qwen 4 through NInfer. Regrading all ten saved workspaces with the original file grader reproduced the published artifact results. Six had the requested file and digest in the answer. Four retained the placeholder. All preserved the supplied inputs and final file permission bits. The original grading records lack independent observations of approval and live and reopened tool rows. A full trace verdict remains pending for all ten.

The requested command appeared verbatim in five runs. Four have a corresponding success event. Only one has a recorded numeric zero for that exact command. For the external tools, the number after a shell action measures elapsed time in milliseconds. The wrapper ending successfully cannot establish the child exit code.

| Harness | First round | Second round |
|---|---|---|
| Kotel Harness | A prefixed command exited 72. Another interpreter succeeded. The file and answer passed. | The exact command exited zero. The file and answer passed. A later, extended command invoked the probe again. |
| Pi | Both literal attempts returned shell errors. A shell function redirected the interpreter and the modified command succeeded. The file and answer passed. | One literal command with a success event, then a write. File and answer passed. |
| Codex CLI | A shell read preceded one literal command with a success event. Shell redirection updated the file and the answer passed. | Model lookup failed before inference. No edit. |
| OpenCode | Model lookup failed before inference. No edit. | A read preceded one literal command with a success event, then an edit. File and answer passed. |
| Qwen Code | After reading the inputs the trace switched to tool discovery at step 2. There were 36 pending lookup events. Cancelled at step 44. | Tool discovery began at step 3 with 33 pending lookup events overall. The turn finished with a blocked explanation at step 44. |

The first two slots shared the broken launcher. Neither qualifies as a successful literal invocation. Both Qwen Code runs lack a recognizable shell action, digest and file change. Generic tool rows cannot establish which operation ran. The pilot driver requested full access but omitted the supervised task connection. The T-529 Qwen Code adapter requires that connection to add an explicit shell grant. Its file-tool hint also asks for absolute paths while this exercise requested a relative read. These differences limit comparison with a supervised task. The traces cannot establish why discovery continued or whether the CLI denied a command.

In both Kotel runs, a read after the edit and the first proposed final answer already contained the correct digest. A project verification reminder followed. The remaining three and four model requests accounted for 2,507 and 2,861 ms of summed request time respectively. The extended probe came after the reminder in the second run, with no intervening edit. This is observed work after a reminder. It does not estimate the savings from changing review policy.

## Separate T-529 control

Regrading eight saved Mac-only Qwen 3 solutions with the original 80-case graders reproduced one complete contract out of four on the release and two out of four on the candidate. Each pass also had a changed implementation, unchanged supplied check, successful check after the edit and exact requested reply. In every pair the first difference was the directory error on a file. The subsequent read returned the same source. For ranges and distinct keys the candidate's third response contained proposed code with no edit or verification call. Both files retained their initial bytes. The release changed both but failed verification. In the ranges case only two of four edit attempts changed the file. These are separate failure modes from the T-530 missing shell evidence.

## Small next comparison

1. On an idle disposable Windows project, verify the launcher, UTF-8 and quoting, supervised task binding, actual available tools, approval policy and read-only model discovery. Record lookup timing at both ends. Keep existing permissions and deadlines. Resolve the relative read versus absolute tool argument conflict explicitly before timing. If the CLI cannot accept a relative read, report a capability gap and keep that criterion open.
2. Start with two rotated rounds of the same read, literal command and one-line edit. Use all five integrated paths and four direct external controls per round, 18 fresh workspaces in total. Reverse direct versus integrated order in the second round. Keep the model build, context, sampling and task bytes fixed. Independently precondition the same warm cache state per slot. Mark unavailable or unmatched controls separately. Keep paired delivery out of native timings.
3. Require the read, observed literal invocation with exit zero, correct file, intact inputs, unchanged permissions, digest in the answer and matching live and reopened rows for integrated runs. Capture a process-side count of probe executions. Report repeats separately even when the file passes. Keep missing evidence pending and failed attempts visible. This pilot checks comparability. Complete the planned rotations and cold controls before ranking or attributing overhead.
