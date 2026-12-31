import { type Currency, issuers } from "./currencies";

const HORIZON_URL = "https://horizon-testnet.stellar.org";
const FRIENDBOT_URL = "https://friendbot.stellar.org";
// The faucet gives 10,000 test XLM. Any that the swap does not need stays put.
const MAX_XLM_TO_SWAP = "9000";

export interface PaymentRequest {
  address: string;
  memoType: string;
  memo: string;
  amount: string;
  currency: Currency;
}

/**
 * Pays like a customer would, from a new test wallet made in this browser. The
 * shop's server takes no part, so it only learns of the payment through Inlet.
 */
export async function payWithTestWallet(
  request: PaymentRequest,
  onStep: (message: string) => void,
): Promise<string> {
  const { Asset, BASE_FEE, Horizon, Keypair, Memo, Networks, Operation, TransactionBuilder } =
    await import("@stellar/stellar-sdk");

  onStep("Making a test wallet and filling it with free test XLM");
  const wallet = Keypair.random();
  const funded = await fetch(`${FRIENDBOT_URL}?addr=${wallet.publicKey()}`);
  if (!funded.ok) throw new Error("Stellar's test faucet didn't respond.");

  onStep("Sending the payment on Stellar");
  const horizon = new Horizon.Server(HORIZON_URL);
  const account = await horizon.loadAccount(wallet.publicKey());
  const issuer = issuers[request.currency];
  // A new wallet only holds XLM, so for a token it swaps XLM on the way.
  const payment = issuer
    ? Operation.pathPaymentStrictReceive({
        sendAsset: Asset.native(),
        sendMax: MAX_XLM_TO_SWAP,
        destination: request.address,
        destAsset: new Asset(request.currency, issuer),
        destAmount: request.amount,
      })
    : Operation.payment({ destination: request.address, asset: Asset.native(), amount: request.amount });
  const tx = new TransactionBuilder(account, { fee: BASE_FEE, networkPassphrase: Networks.TESTNET })
    .addOperation(payment)
    .addMemo(request.memoType === "id" ? Memo.id(request.memo) : Memo.text(request.memo))
    .setTimeout(60)
    .build();
  tx.sign(wallet);
  return (await horizon.submitTransaction(tx)).hash;
}
