// Browser code: ask the backend for a greeting and show it. Server data goes into the page with
// textContent, which treats it as plain text, so it can't inject markup.
const form = document.querySelector("#greet-form");
const output = document.querySelector("#greeting");
let latest = 0; // only the newest request may update the page

async function showGreeting(name) {
  const request = ++latest;
  let text;
  try {
    const res = await fetch(`/api/greeting?name=${encodeURIComponent(name)}`);
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    text = (await res.json()).message;
  } catch (err) {
    text = `Could not reach the server (${err.message}).`;
  }
  if (request === latest) {
    output.textContent = text;
  }
}

form.addEventListener("submit", (event) => {
  event.preventDefault();
  showGreeting(new FormData(form).get("name") ?? "");
});

showGreeting("");
