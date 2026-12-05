// Browser code: ask the backend for a greeting and show it. Server data goes into the page with
// textContent, which treats it as plain text, so it can't inject markup.
const form = document.querySelector("#greet-form");
const output = document.querySelector("#greeting");

async function showGreeting(name) {
  try {
    const res = await fetch(`/api/greeting?name=${encodeURIComponent(name)}`);
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    const { message } = await res.json();
    output.textContent = message;
  } catch (err) {
    output.textContent = `Could not reach the server (${err.message}).`;
  }
}

form.addEventListener("submit", (event) => {
  event.preventDefault();
  showGreeting(new FormData(form).get("name") ?? "");
});

showGreeting("");
