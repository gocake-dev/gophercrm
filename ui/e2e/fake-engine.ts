import http from 'node:http';
import { HOOK_PORT } from './helpers';

export interface FakeEngineRequest {
  /** First path segment: the provider the base URL override was given for. */
  engine: string;
  path: string;
  headers: http.IncomingHttpHeaders;
  prompt: string;
}

/**
 * A tiny stand-in for the answer engines. It speaks the two wire formats the
 * backend uses (Anthropic Messages and OpenAI chat completions), answers with
 * `answer(prompt, engine)` and fails with HTTP 401 for engines in `failing`.
 * Point a provider at it with base_url_override = `${url}/<engine>`.
 * It listens on HOOK_PORT, the one loopback port the E2E backend may reach.
 */
export class FakeEngine {
  readonly url = `http://127.0.0.1:${HOOK_PORT}`;
  readonly requests: FakeEngineRequest[] = [];
  readonly failing = new Set<string>();
  answer: (prompt: string, engine: string) => string = () => '';

  private server = http.createServer((req, res) => {
    const chunks: Buffer[] = [];
    req.on('data', (c: Buffer) => chunks.push(c));
    req.on('end', () => {
      const path = req.url ?? '';
      const engine = path.split('/')[1] ?? '';
      const body = JSON.parse(Buffer.concat(chunks).toString('utf8') || '{}');
      const anthropic = path.endsWith('/v1/messages');
      const content = body.messages?.[0]?.content;
      const prompt: string = anthropic ? content?.[0]?.text ?? '' : content ?? '';
      this.requests.push({ engine, path, headers: req.headers, prompt });

      res.setHeader('Content-Type', 'application/json');
      if (this.failing.has(engine)) {
        res.setHeader('x-should-retry', 'false');
        res.statusCode = 401;
        res.end(JSON.stringify({ error: { type: 'authentication_error', message: 'invalid api key' } }));
        return;
      }
      const text = this.answer(prompt, engine);
      res.end(
        JSON.stringify(
          anthropic
            ? {
                id: 'msg_e2e',
                type: 'message',
                role: 'assistant',
                model: body.model,
                content: [{ type: 'text', text }],
                stop_reason: 'end_turn',
                stop_sequence: null,
                usage: { input_tokens: 1, output_tokens: 1 },
              }
            : {
                id: 'chatcmpl-e2e',
                object: 'chat.completion',
                created: 1,
                model: body.model,
                choices: [{ index: 0, finish_reason: 'stop', message: { role: 'assistant', content: text } }],
              },
        ),
      );
    });
  });

  start(): Promise<void> {
    return new Promise((resolve, reject) => {
      this.server.once('error', reject);
      this.server.listen(HOOK_PORT, '127.0.0.1', () => resolve());
    });
  }

  stop(): Promise<void> {
    return new Promise((resolve) => this.server.close(() => resolve()));
  }
}
