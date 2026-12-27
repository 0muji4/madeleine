// The script of the pages for registering a passkey and logging in.
// It converts the values itself, because browsers older than Chrome 129 and Safari 18.4 cannot convert the options from JSON.

const decode = (text) =>
  Uint8Array.from(atob(text.replaceAll('-', '+').replaceAll('_', '/')), (c) => c.charCodeAt(0));

const encode = (buffer) =>
  btoa(String.fromCharCode(...new Uint8Array(buffer)))
    .replaceAll('+', '-')
    .replaceAll('/', '_')
    .replaceAll('=', '');

async function post(path, body) {
  const response = await fetch(path, {method: 'POST', body: JSON.stringify(body)});
  if (!response.ok) {
    throw new Error(await response.text());
  }
  return response;
}

async function register() {
  // The token is in the fragment, which browsers do not send, so that it does not remain in the logs of proxies.
  const token = location.hash.slice(1);
  const options = await (await post('/register/options', {token})).json();
  options.challenge = decode(options.challenge);
  options.user.id = decode(options.user.id);
  for (const credential of options.excludeCredentials ?? []) {
    credential.id = decode(credential.id);
  }
  const {id, type, response} = await navigator.credentials.create({publicKey: options});
  await post('/register', {
    token,
    credential: {
      id,
      rawId: id,
      type,
      response: {
        clientDataJSON: encode(response.clientDataJSON),
        attestationObject: encode(response.attestationObject),
      },
    },
  });
  location.replace('/');
}

async function logIn() {
  const options = await (await post('/login/options', {})).json();
  options.challenge = decode(options.challenge);
  const {id, type, response} = await navigator.credentials.get({publicKey: options});
  await post('/login', {
    id,
    rawId: id,
    type,
    response: {
      clientDataJSON: encode(response.clientDataJSON),
      authenticatorData: encode(response.authenticatorData),
      signature: encode(response.signature),
      userHandle: encode(response.userHandle),
    },
  });
  // The login page is in place of the page that the operator opened, so reloading shows that page.
  location.reload();
}

function explain(error) {
  switch (error.name) {
    case 'InvalidStateError':
      return 'This device already has a passkey for you. Log in with it.';
    case 'NotAllowedError':
      return 'The passkey was not used. Try again.';
    default:
      return error.message;
  }
}

function run(button, action) {
  button?.addEventListener('click', async () => {
    const message = document.getElementById('message');
    message.textContent = '';
    button.disabled = true;
    try {
      await action();
    } catch (error) {
      message.textContent = explain(error);
      button.disabled = false;
    }
  });
}

run(document.getElementById('register'), register);
run(document.getElementById('log-in'), logIn);
