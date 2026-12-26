using System;
using FM27MetaScout.ReaderApp;

internal static class ContractTypesTests
{
    private static void Main()
    {
        for (int status = 0; status <= byte.MaxValue; status++)
            if (ContractTypes.Label((byte)status) != (status == 2 ? "non-contract" : null))
                throw new Exception($"Unexpected classification for {status}");
        Console.WriteLine("256 contract status checks passed.");
    }
}
