"use client";

import { useRef, useState, type FormEvent } from "react";

export function Greeter() {
  const [name, setName] = useState("");
  const [message, setMessage] = useState("");
  const latest = useRef(0); // only the newest request may update the message

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const request = ++latest.current;
    let text: string;
    try {
      const res = await fetch(`/api/greeting?name=${encodeURIComponent(name)}`);
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const data: { message: string } = await res.json();
      text = data.message;
    } catch (err) {
      text = `Could not reach the server (${(err as Error).message}).`;
    }
    if (request === latest.current) {
      setMessage(text);
    }
  }

  return (
    <>
      <form onSubmit={onSubmit}>
        <label htmlFor="name">Your name</label>
        <input id="name" value={name} onChange={(e) => setName(e.target.value)} placeholder="Ada" />
        <button type="submit">Greet me</button>
      </form>
      <p role="status">{message}</p>
    </>
  );
}
