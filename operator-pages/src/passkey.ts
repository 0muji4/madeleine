import {post} from './api.js';

// Convert the values here, because browsers older than Chrome 129 and Safari 18.4 cannot convert the options from JSON.

const decode = (text: string) =>
  Uint8Array.from(
    atob(text.replaceAll('-', '+').replaceAll('_', '/')),
    character => character.charCodeAt(0),
  );

const encode = (buffer: ArrayBuffer) =>
  btoa(String.fromCharCode(...new Uint8Array(buffer)))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '');

/** Registers a passkey of this device for the operator of the registration URL or, without a token in the URL, for the one who has logged in. */
export async function register(): Promise<void> {
  // The token is in the fragment, which browsers do not send, so that it does not remain in the logs of proxies.
  const token = location.hash.slice(1);
  const options = await (await post('/register/options', {token})).json();
  options.challenge = decode(options.challenge);
  options.user.id = decode(options.user.id);
  for (const credential of options.excludeCredentials ?? []) {
    credential.id = decode(credential.id);
  }
  const {id, type, response} = (await navigator.credentials.create({
    publicKey: options,
  })) as PublicKeyCredential;
  const {clientDataJSON, attestationObject} =
    response as AuthenticatorAttestationResponse;
  await post('/register', {
    token,
    credential: {
      id,
      rawId: id,
      type,
      response: {
        clientDataJSON: encode(clientDataJSON),
        attestationObject: encode(attestationObject),
      },
    },
  });
}

/** Logs in with a passkey that the operator chooses. */
export async function logIn(): Promise<void> {
  const options = await (await post('/login/options', {})).json();
  options.challenge = decode(options.challenge);
  const {id, type, response} = (await navigator.credentials.get({
    publicKey: options,
  })) as PublicKeyCredential;
  const {clientDataJSON, authenticatorData, signature, userHandle} =
    response as AuthenticatorAssertionResponse;
  await post('/login', {
    id,
    rawId: id,
    type,
    response: {
      clientDataJSON: encode(clientDataJSON),
      authenticatorData: encode(authenticatorData),
      signature: encode(signature),
      // The login allows only discoverable passkeys, which always return the user handle.
      userHandle: encode(userHandle!),
    },
  });
}

/** Returns the message to show for an error of register or logIn. */
export function explain(error: unknown): string {
  const {name, message} = error as Error;
  switch (name) {
    case 'InvalidStateError':
      return 'This device already has a passkey for you. Log in with it.';
    case 'NotAllowedError':
      return 'The passkey was not used. Try again.';
    default:
      return message;
  }
}
