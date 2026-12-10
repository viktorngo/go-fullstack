import {
  todoServiceCreateTodo,
  todoServiceListTodos,
  type TodoV1Todo,
} from '../clients/typescript/generated/index.js';

export type { TodoV1Todo as Todo };

export async function listTodos(): Promise<TodoV1Todo[]> {
  const { data } = await todoServiceListTodos({ throwOnError: true });
  return data.todos ?? [];
}

export async function createTodo(title: string): Promise<void> {
  await todoServiceCreateTodo({ body: { title }, throwOnError: true });
}
