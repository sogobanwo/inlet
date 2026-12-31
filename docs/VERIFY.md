# Verify a deposit yourself

This asks the contract on Stellar testnet directly. Nothing goes through Inlet,
and you don't need an account, only the
[Stellar CLI](https://developers.stellar.org/docs/tools/cli).

```sh
stellar contract invoke --network testnet --send no \
  --source-account GBE75VDG7LD7LK6TCNUTEBOO4DRT2EFSSDY3BUIGR3ENTZ335SHZHJFT \
  --id CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA \
  -- verify --root c6e3cade2454ce675011bccf16b8f47a6149854846fdf3f748942621d2780af2 \
  --transfer '{
  "chain": "stellar",
  "tx_hash": "0b34028eac808837de54903f16f82eee5ce775db6451a6dd485cf74e42845f39",
  "event_index": 0,
  "from_address": "GBE75VDG7LD7LK6TCNUTEBOO4DRT2EFSSDY3BUIGR3ENTZ335SHZHJFT",
  "to_address": "GDJDVXFPSGO5UAHYOCTTYGE6WRVJEQXUNMMU2SZEIUXNMVEIWI6A4ERW",
  "amount_raw": "25000000",
  "asset_id": "6e5d3ff7-283a-4edb-945a-06da55f7c140",
  "customer_id": "2a2629b7-9f92-4675-b608-f660419bb6de",
  "salt": "c5693a77641885ea04a77cdb9d90e217"
}' \
  --proof '[
  {"hash": "0b67bf8a2612b2f68551ec3519db46505d2186cc11712ba86f0fdd1be82a3c6e", "left": true}
]'
```

It returns when the batch was published:

```json
{"ledger":6485260,"timestamp":1798449961,"tx_count":2}
```

Now try to cheat. Change one digit of `customer_id` to claim the deposit for
someone else, or change `amount_raw`. Either way it returns `null`.

You can also look up [the deposit](https://stellar.expert/explorer/testnet/tx/0b34028eac808837de54903f16f82eee5ce775db6451a6dd485cf74e42845f39)
and [the transaction that published its batch](https://stellar.expert/explorer/testnet/tx/9487b6ce9e2b08901bbb1029b89dd3125d059af029c33160e0689c3ca3723452).

## Other transactions to check

| What | Where to check it |
| --- | --- |
| Proof registry contract | [`CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA`](https://stellar.expert/explorer/testnet/contract/CCOPCYEWRC5HSS5E5LMBKV2WP26KCL7FFXLAQUCUISOARQCDDJ5KPEDA) |
| A shop customer paid 8 USDC | [`26c542b35a7d12caf38ba21b98031aa6418571497cdb848382c2ff2a0ac9786b`](https://stellar.expert/explorer/testnet/tx/26c542b35a7d12caf38ba21b98031aa6418571497cdb848382c2ff2a0ac9786b) |
| Inlet published the proof of that payment | [`86a17e2322931ecb64aa6ce02c28efc303fe4b912f5e947bc17011abe582a2ef`](https://stellar.expert/explorer/testnet/tx/86a17e2322931ecb64aa6ce02c28efc303fe4b912f5e947bc17011abe582a2ef) |
| A shop order received 0.001 EURC | [`d9d008cbd6db9d7c25747f6b51841368c94b8bc14483468504cef17aa9f3842b`](https://stellar.expert/explorer/testnet/tx/d9d008cbd6db9d7c25747f6b51841368c94b8bc14483468504cef17aa9f3842b) |
