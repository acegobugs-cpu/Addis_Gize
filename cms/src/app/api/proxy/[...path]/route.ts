// app/api/proxy/route.ts
import { NextRequest, NextResponse } from "next/server";
import { client } from "@/app/lib/client";

async function proxyHandler(req: NextRequest) {
  const targetPath = req.nextUrl.pathname.replace(/^\/api\/proxy/, "");
  const searchParams = req.nextUrl.search; 
  const finalPath = `${targetPath}${searchParams}`;

  const method = req.method.toUpperCase();
  const isMutation = ["POST", "PUT", "DELETE", "PATCH"].includes(method);
  const incomingCsrfToken = req.headers.get("X-CSRF-Token") || undefined;

  let body: any = undefined;
  if (isMutation && req.headers.get("content-type")?.includes("application/json")) {
    try {
      body = await req.json();
    } catch {
      // Handle empty body gracefully
    }
  }

  try {
    let apiRes: Response;
    const options = { csrfToken: incomingCsrfToken };
    
    if (method === "POST") apiRes = await client.post(finalPath, body, options);
    else if (method === "PUT") apiRes = await client.put(finalPath, body, options);
    else if (method === "DELETE") apiRes = await client.delete(finalPath, options);
    else if (method === "PATCH") apiRes = await client.patch(finalPath, body, options);
    else apiRes = await client.get(finalPath, options);

    // 1. Forward the exact status code from the backend
    const status = apiRes.status;

    // 2. Safely read the response body as text to prevent stream consumption errors
    const responseText = await apiRes.text();
    let responseBody = responseText;
    try {
      // Attempt to parse as JSON if it exists, otherwise leave as string/empty
      if (responseText) responseBody = JSON.parse(responseText);
    } catch {}

    // 3. Propagate all headers cleanly back to the browser
    const resHeaders = new Headers();
    
    // Copy safe headers from the backend response
    apiRes.headers.forEach((value, key) => {
      // Do not forward content-encoding/length since we consumed the body
      const safeKey = key.toLowerCase();
      if (!["content-encoding", "content-length", "transfer-encoding"].includes(safeKey)) {
        // Use append to handle multiple Set-Cookie headers correctly
        resHeaders.append(key, value); 
      }
    });

    return NextResponse.json(responseBody, {
      status,
      headers: resHeaders,
    });

  } catch (error) {
    console.error(`Proxy failure on ${method} ${finalPath}:`, error);
    return NextResponse.json({ error: "Internal Gateway Error" }, { status: 502 });
  }
}

export {
  proxyHandler as GET,
  proxyHandler as POST,
  proxyHandler as PUT,
  proxyHandler as DELETE,
  proxyHandler as PATCH,
};