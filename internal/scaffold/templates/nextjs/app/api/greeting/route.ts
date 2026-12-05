import { greet } from "@/lib/greeting";

export function GET(request: Request): Response {
  const name = new URL(request.url).searchParams.get("name") ?? "";
  return Response.json({ message: greet(name) });
}
