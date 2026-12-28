import { createServer } from "node:net";
import { smtpPort } from "./ports";

// A mail server that keeps messages in memory. No email leaves this computer.
export async function openMailbox() {
  const messages: string[] = [];
  const server = createServer((socket) => {
    let buffer = "";
    let inMessage = false;
    socket.on("error", () => socket.destroy());
    socket.write("220 test\r\n");
    socket.on("data", (chunk) => {
      buffer += chunk.toString("utf8");
      for (;;) {
        const end = buffer.indexOf(inMessage ? "\r\n.\r\n" : "\r\n");
        if (end < 0) return;
        const text = buffer.slice(0, end);
        buffer = buffer.slice(end + (inMessage ? 5 : 2));
        if (inMessage) {
          // Join quoted-printable line breaks so links can be read whole.
          messages.push(text.replaceAll("=\r\n", "").replace(/=([0-9A-F]{2})/g, (_, hex: string) => String.fromCharCode(parseInt(hex, 16))));
          inMessage = false;
          socket.write("250 saved\r\n");
        } else if (/^DATA/i.test(text)) {
          inMessage = true;
          socket.write("354 go\r\n");
        } else if (/^QUIT/i.test(text)) {
          socket.end("221 bye\r\n");
        } else {
          socket.write("250 ok\r\n");
        }
      }
    });
  });
  await new Promise<void>((resolve, reject) => server.once("error", reject).listen(smtpPort, "127.0.0.1", resolve));
  return { messages, close: () => new Promise<void>((resolve) => server.close(() => resolve())) };
}
