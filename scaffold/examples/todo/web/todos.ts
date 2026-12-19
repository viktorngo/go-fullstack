import {
  todoServiceCreateTodo,
  todoServiceListTodos,
  type TodoV1Todo,
} from '../clients/typescript/generated/index.js';

export type { TodoV1Todo as Todo };

export async function listTodos(pageToken?: string) {
  const { data } = await todoServiceListTodos({
    query: pageToken ? { pageToken } : undefined,
    throwOnError: true,
  });
  return { items: data.todos ?? [], nextPageToken: data.nextPageToken };
}

export async function createTodo(title: string): Promise<void> {
  await todoServiceCreateTodo({ body: { title }, throwOnError: true });
}
