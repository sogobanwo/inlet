extern crate std;

use soroban_sdk::{
    testutils::{Address as _, Events as _, Ledger as _},
    vec, Address, BytesN, Env, String, Vec,
};

use crate::{Anchor, Error, ProofRegistry, ProofRegistryClient, ProofStep, Transfer};

// The fixture of backend/pkg/merkle/merkle_test.go, computed independently in
// Python. Passing here proves the contract agrees with the backend and SDK.
const L1: &str = "3c40f33a87146561e3ed59b1ab191c99e048d22e8e8d8998acd3ec06cb408f9c";
const L2: &str = "d16053473bd4017240fa67486db84c3b9dff82fab4ab6d500504888c6772d68f";
const ROOT: &str = "e27941c88c096f64b19f53ced411a375eb13150549e7111cf8a7ba9f57c52ecd";

fn hash(env: &Env, hex: &str) -> BytesN<32> {
    let mut out = [0u8; 32];
    for (i, b) in out.iter_mut().enumerate() {
        *b = u8::from_str_radix(&hex[i * 2..i * 2 + 2], 16).unwrap();
    }
    BytesN::from_array(env, &out)
}

fn deposit(env: &Env) -> Transfer {
    let s = |v| String::from_str(env, v);
    Transfer {
        chain: s("stellar"),
        customer_id: s("customer-ada"),
        tx_hash: s("innerhash01"),
        event_index: 0,
        from_address: s("GAAA"),
        salt: s("00112233445566778899aabbccddeeff"),
        to_address: s("GBBB"),
        amount_raw: s("10000000"),
        asset_id: s("asset-xlm"),
    }
}

fn proof(env: &Env) -> Vec<ProofStep> {
    vec![
        env,
        ProofStep {
            hash: hash(env, L1),
            left: false,
        },
        ProofStep {
            hash: hash(env, L2),
            left: false,
        },
    ]
}

fn setup() -> (Env, ProofRegistryClient<'static>, Address) {
    let env = Env::default();
    env.ledger().set_sequence_number(100);
    env.ledger().set_timestamp(1_700_000_000);
    let anchorer = Address::generate(&env);
    let id = env.register(ProofRegistry, (&anchorer,));
    (env.clone(), ProofRegistryClient::new(&env, &id), anchorer)
}

#[test]
fn verifies_a_deposit_in_a_published_batch() {
    let (env, client, _) = setup();
    let root = hash(&env, ROOT);
    assert_eq!(
        client.verify(&root, &deposit(&env), &proof(&env)),
        None,
        "not published yet"
    );

    env.mock_all_auths();
    let record = client.anchor(&root, &3);
    assert_eq!(
        record,
        Anchor {
            ledger: 100,
            timestamp: 1_700_000_000,
            tx_count: 3
        }
    );
    assert_eq!(
        client.verify(&root, &deposit(&env), &proof(&env)),
        Some(record)
    );
}

#[test]
fn rejects_anything_altered() {
    let (env, client, _) = setup();
    env.mock_all_auths();
    let root = hash(&env, ROOT);
    client.anchor(&root, &3);
    let s = |v| String::from_str(&env, v);
    let good = deposit(&env);

    for bad in [
        Transfer {
            amount_raw: s("10000001"),
            ..good.clone()
        },
        Transfer {
            to_address: s("GCCC"),
            ..good.clone()
        },
        // The same deposit, claimed by someone else.
        Transfer {
            customer_id: s("customer-bob"),
            ..good.clone()
        },
        Transfer {
            salt: s("ffeeddccbbaa99887766554433221100"),
            ..good.clone()
        },
        Transfer {
            event_index: 1,
            ..good.clone()
        },
        // Same bytes once joined, but split differently between fields.
        Transfer {
            from_address: s("GAAA|GBBB"),
            to_address: s(""),
            ..good.clone()
        },
    ] {
        assert_eq!(client.verify(&root, &bad, &proof(&env)), None);
    }

    let mut flipped = proof(&env);
    flipped.set(
        0,
        ProofStep {
            hash: hash(&env, L1),
            left: true,
        },
    );
    assert_eq!(client.verify(&root, &good, &flipped), None);
    assert_eq!(client.verify(&root, &good, &vec![&env]), None);

    let mut endless = Vec::new(&env);
    for _ in 0..33 {
        endless.push_back(ProofStep {
            hash: hash(&env, L1),
            left: true,
        });
    }
    assert_eq!(client.verify(&root, &good, &endless), None);
}

#[test]
fn multi_digit_event_index_matches_the_backend() {
    let (env, client, _) = setup();
    env.mock_all_auths();
    // sha256("stellar|innerhash01|4294967295|GAAA|GBBB|10000000|asset-xlm|customer-ada|00112233445566778899aabbccddeeff")
    let leaf = env.crypto().sha256(&soroban_sdk::Bytes::from_slice(
        &env,
        b"stellar|innerhash01|4294967295|GAAA|GBBB|10000000|asset-xlm|customer-ada|00112233445566778899aabbccddeeff",
    ));
    client.anchor(&leaf.to_bytes(), &1);
    let t = Transfer {
        event_index: u32::MAX,
        ..deposit(&env)
    };
    assert!(client.verify(&leaf.to_bytes(), &t, &vec![&env]).is_some());
}

#[test]
fn publishing_twice_keeps_the_first_record() {
    let (env, client, _) = setup();
    env.mock_all_auths();
    let root = hash(&env, ROOT);
    let first = client.anchor(&root, &3);
    assert_eq!(env.events().all().events().len(), 1);

    env.ledger().set_sequence_number(200);
    assert_eq!(client.anchor(&root, &9), first);
    assert_eq!(env.events().all().events().len(), 0, "no second event");
    assert_eq!(client.get_anchor(&root), Some(first));
}

#[test]
fn only_the_anchorer_can_publish_or_hand_over() {
    let (env, client, anchorer) = setup();
    let root = hash(&env, ROOT);
    assert!(client.try_anchor(&root, &3).is_err());
    assert!(client.try_set_anchorer(&Address::generate(&env)).is_err());
    assert_eq!(client.anchorer(), anchorer);
    assert_eq!(client.get_anchor(&root), None);

    env.mock_all_auths();
    let next = Address::generate(&env);
    client.set_anchorer(&next);
    let signers: std::vec::Vec<Address> = env.auths().into_iter().map(|(a, _)| a).collect();
    assert!(signers.contains(&anchorer) && signers.contains(&next));
    assert_eq!(client.anchorer(), next);
}

#[test]
fn rejects_an_empty_batch() {
    let (env, client, _) = setup();
    env.mock_all_auths();
    assert_eq!(
        client.try_anchor(&hash(&env, ROOT), &0),
        Err(Ok(Error::EmptyBatch.into()))
    );
}
