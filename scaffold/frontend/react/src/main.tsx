import { createRoot } from 'react-dom/client';

const projectName = "{{SERVICE_NAME}}";

function App() {
  return (
    <main>
      <h1>{projectName}</h1>
      <p>This is a static intro page generated with go-fullstack. Replace it with your application.</p>
      <h2>Stack</h2>
      <ul>
        <li>Go for the backend runtimes under <code>cmd/server</code>: Kratos for REST and gRPC, franz-go for Kafka, Temporal for workflows</li>
        <li>Protobuf API contracts under <code>api/</code>, generated with buf</li>
        <li>Wire for dependency injection, one injector per runtime</li>
        <li>Optional components for REST, gRPC, a Kafka consumer, a Temporal worker and a cron job</li>
      </ul>
      <h2>Documentation</h2>
      <p>Start with <code>README.md</code> in the project root. It covers the layering contract, how to add your first resource and how to manage components.</p>
    </main>
  );
}

createRoot(document.querySelector('#app')!).render(<App />);
