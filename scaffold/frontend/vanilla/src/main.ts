const projectName = "{{SERVICE_NAME}}";

const stack = [
  'Go for the backend runtimes under <code>cmd/server</code>: Kratos for REST and gRPC, franz-go for Kafka, Temporal for workflows',
  'Protobuf API contracts under <code>api/</code>, generated with buf',
  'Wire for dependency injection, one injector per runtime',
  'Optional components for REST, gRPC, a Kafka consumer, a Temporal worker and a cron job',
];

const app = document.querySelector('#app')!;
app.innerHTML = `
  <main>
    <h1></h1>
    <p>This is a static intro page generated with go-fullstack. Replace it with your application.</p>
    <h2>Stack</h2>
    <ul>${stack.map((item) => `<li>${item}</li>`).join('')}</ul>
    <h2>Documentation</h2>
    <p>Start with <code>README.md</code> in the project root. It covers the layering contract, how to add your first resource and how to manage components.</p>
  </main>`;
app.querySelector('h1')!.textContent = projectName;

export {}; // makes this file a module, so main.test.ts can import it
