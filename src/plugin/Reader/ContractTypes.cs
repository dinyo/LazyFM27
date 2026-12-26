namespace FM27MetaScout.ReaderApp;

internal static class ContractTypes
{
    // FM ContractStatus (Csts), separate from PlayerStatusFlag.OutOfContract.
    internal static string Label(byte status) => status == 2 ? "non-contract" : null;
}
