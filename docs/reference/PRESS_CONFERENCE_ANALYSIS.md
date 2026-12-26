# Press conference override: FM 27.2.1 crash review

The prototype caused a Holiday crash on its first attempt. The BepInEx log had no native stack trace.

- `0x29c8fd0` takes five arguments. It reads a conference context through `RCX`, uses `RDX` as an optional person in a candidate vector, and reads byte fields through `R8` and `R9`. The fifth argument is a separate optional context. For example, `0x29acd64` passes the human person's address (`owner + 0x440`) in `RDX`. Treating `RDX` as a history object was incorrect.
- The resolver returns an owner view whose first header field resolves to the embedded person (`owner + 0x440`). The prototype returned the raw `PERSON` pointer. `0x29acd64` then applied the owner's adjustment again; for a `PERSON` vtable that adjustment was not the owner adjustment. It is now corrected: `Resolve` returns the validated owner view, and caller adjustment resolves it to the human `PERSON`.
- `0x29ac3a0` takes nine arguments. It stores the incoming person at history `+0x80`, and a separately resolved pointer at `+0x88`. When the fifth argument is present, the latter pointer comes from `0x1279670` and a virtual-base adjustment. The two fields are not interchangeable. The prototype also risked changing the record after it was associated with the original person.

The resolver is used before answers are generated as well as in follow-up processing. Returning a different speaker there could affect who answers; the owner-view correction preserves the expected pointer format but still needs runtime validation on a backup save for Send Assistant, Holiday, and automatic delegation.
