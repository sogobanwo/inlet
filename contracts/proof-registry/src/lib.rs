//! Inlet proof registry.
//!
//! Inlet groups confirmed deposits into batches and publishes each batch's
//! Merkle root here. Anyone holding a deposit and its proof can then check,
//! without trusting Inlet's servers, that the deposit was in a published batch,
//! which customer it was credited to, and when it was published.
//!
//! The hashing matches backend/pkg/merkle and sdk/src/merkle.ts:
//!
//! ```text
//! leaf = SHA-256("chain|tx_hash|event_index|from|to|amount_raw|asset_id|customer_id|salt")
//! node = SHA-256(left || right)      raw 32-byte digests, odd node promotes
//! ```
#![no_std]

use soroban_sdk::{
    contract, contracterror, contractevent, contractimpl, contracttype, panic_with_error, Address,
    Bytes, BytesN, Env, String, Vec,
};

/// Deeper than any real batch: 2^32 deposits.
const MAX_PROOF_STEPS: u32 = 32;

#[contracterror]
#[derive(Copy, Clone, Debug, Eq, PartialEq)]
#[repr(u32)]
pub enum Error {
    EmptyBatch = 1,
}

#[contracttype]
#[derive(Clone)]
enum DataKey {
    Anchorer,
    Root(BytesN<32>),
}

/// When a root was published, and how many deposits it covers.
#[contracttype]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Anchor {
    pub ledger: u32,
    pub timestamp: u64,
    pub tx_count: u32,
}

/// A deposit and the customer it was credited to, with every field exactly as
/// Inlet's API returns it. `salt` is random per deposit, so nobody can work out
/// the customer by guessing.
#[contracttype]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Transfer {
    pub amount_raw: String,
    pub asset_id: String,
    pub chain: String,
    pub customer_id: String,
    pub event_index: u32,
    pub from_address: String,
    pub salt: String,
    pub to_address: String,
    pub tx_hash: String,
}

/// One step from leaf to root. `left` is true when `hash` is the left sibling.
#[contracttype]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct ProofStep {
    pub hash: BytesN<32>,
    pub left: bool,
}

#[contractevent]
#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Anchored {
    #[topic]
    pub root: BytesN<32>,
    pub tx_count: u32,
}

#[contract]
pub struct ProofRegistry;

#[contractimpl]
impl ProofRegistry {
    pub fn __constructor(env: Env, anchorer: Address) {
        env.storage().instance().set(&DataKey::Anchorer, &anchorer);
    }

    /// The only address that may publish roots.
    pub fn anchorer(env: Env) -> Address {
        env.storage().instance().get(&DataKey::Anchorer).unwrap()
    }

    /// Hands publishing to a new address. Both sides must sign, so a typo
    /// cannot lock the registry.
    pub fn set_anchorer(env: Env, new_anchorer: Address) {
        Self::anchorer(env.clone()).require_auth();
        new_anchorer.require_auth();
        env.storage()
            .instance()
            .set(&DataKey::Anchorer, &new_anchorer);
    }

    /// Publishes a batch root. Publishing the same root again changes nothing
    /// and returns the original record, so a caller unsure whether its last
    /// attempt landed can safely retry.
    pub fn anchor(env: Env, root: BytesN<32>, tx_count: u32) -> Anchor {
        Self::anchorer(env.clone()).require_auth();
        if tx_count == 0 {
            panic_with_error!(&env, Error::EmptyBatch);
        }

        let max_ttl = env.storage().max_ttl();
        env.storage().instance().extend_ttl(max_ttl / 2, max_ttl);

        let key = DataKey::Root(root.clone());
        let store = env.storage().persistent();
        if let Some(existing) = store.get(&key) {
            return existing;
        }
        let record = Anchor {
            ledger: env.ledger().sequence(),
            timestamp: env.ledger().timestamp(),
            tx_count,
        };
        store.set(&key, &record);
        store.extend_ttl(&key, max_ttl, max_ttl);
        Anchored { root, tx_count }.publish(&env);
        record
    }

    /// The record for a root, or nothing if it was never published.
    pub fn get_anchor(env: Env, root: BytesN<32>) -> Option<Anchor> {
        env.storage().persistent().get(&DataKey::Root(root))
    }

    /// Returns the anchor record if `transfer` belongs to the published batch
    /// `root`, and nothing otherwise.
    ///
    /// Takes the whole transfer, never a bare leaf hash: a caller could
    /// otherwise present an interior tree node as if it were a deposit.
    pub fn verify(
        env: Env,
        root: BytesN<32>,
        transfer: Transfer,
        proof: Vec<ProofStep>,
    ) -> Option<Anchor> {
        let record = Self::get_anchor(env.clone(), root.clone())?;
        if proof.len() > MAX_PROOF_STEPS {
            return None;
        }
        let mut current = leaf(&env, &transfer)?;
        for step in proof.iter() {
            let (l, r) = if step.left {
                (step.hash, current)
            } else {
                (current, step.hash)
            };
            let mut pair = Bytes::from(l);
            pair.append(&Bytes::from(r));
            current = env.crypto().sha256(&pair).to_bytes();
        }
        (current == root).then_some(record)
    }
}

/// Hashes a transfer, or returns nothing if a field holds a byte that no real
/// field contains. Rejecting the separator keeps a value from moving between
/// fields; requiring printable ASCII keeps raw digests from posing as text.
fn leaf(env: &Env, t: &Transfer) -> Option<BytesN<32>> {
    let mut preimage = Bytes::new(env);
    push_field(&mut preimage, &t.chain)?;
    push_field(&mut preimage, &t.tx_hash)?;
    push_decimal(&mut preimage, t.event_index);
    push_field(&mut preimage, &t.from_address)?;
    push_field(&mut preimage, &t.to_address)?;
    push_field(&mut preimage, &t.amount_raw)?;
    push_field(&mut preimage, &t.asset_id)?;
    push_field(&mut preimage, &t.customer_id)?;
    push_field(&mut preimage, &t.salt)?;
    Some(env.crypto().sha256(&preimage).to_bytes())
}

fn push_field(out: &mut Bytes, field: &String) -> Option<()> {
    let bytes = field.to_bytes();
    if bytes.iter().any(|b| b == b'|' || !b.is_ascii_graphic()) {
        return None;
    }
    separate(out);
    out.append(&bytes);
    Some(())
}

fn push_decimal(out: &mut Bytes, mut n: u32) {
    let mut digits = [0u8; 10];
    let mut start = digits.len();
    loop {
        start -= 1;
        digits[start] = b'0' + (n % 10) as u8;
        n /= 10;
        if n == 0 {
            break;
        }
    }
    separate(out);
    out.extend_from_slice(&digits[start..]);
}

fn separate(out: &mut Bytes) {
    if !out.is_empty() {
        out.push_back(b'|');
    }
}

#[cfg(test)]
mod test;
