"use client";

import { useState, type FormEvent } from "react";

export function Greeter() {
  const [name, setName] = useState("");
  const [message, setMessage] = useState("");

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    try {
      const res = await fetch(`/api/greeting?name=${encodeURIComponent(name)}`);
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const data: { message: string } = await res.json();
      setMessage(data.message);
    } catch (err) {
      setMessage(`Could not reach the server (${(err as Error).message}).`);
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
