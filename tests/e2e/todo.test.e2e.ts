import {expect, test} from './utils_e2e.ts';

test('list shows fixtures and counters', async ({page}) => {
  await page.goto('/');
  await expect(page.locator('#todo-list .todo-item')).toHaveCount(3);
  await expect(page.locator('#todo-counts')).toContainText('2 items left');
});

test('add a todo without reloading the page', async ({page}) => {
  await page.goto('/');
  // a marker on window survives htmx swaps but not a full reload
  await page.evaluate(() => Object.assign(window, {__noReload: true}));

  const input = page.getByLabel('New todo');
  await input.fill('Water the plants');
  await input.press('Enter');

  await expect(page.locator('#todo-list .todo-item').last()).toContainText('Water the plants');
  await expect(page.locator('#todo-counts')).toContainText('3 items left');
  await expect(input).toHaveValue('');
  expect(await page.evaluate(() => (window as unknown as {__noReload?: boolean}).__noReload)).toBe(true);
});

test('toggle, edit and delete', async ({page}) => {
  await page.goto('/');
  const item = page.locator('#todo-1');

  await item.getByRole('checkbox').click();
  await expect(item).toHaveAttribute('data-done', 'true');
  await expect(page.locator('#todo-counts')).toContainText('1 item left');

  await item.locator('.todo-title').dblclick();
  const title = item.getByLabel('Title');
  await title.fill('Buy oat milk');
  await title.press('Enter');
  await expect(item.locator('.todo-title')).toHaveText('Buy oat milk');

  await item.hover();
  await item.getByRole('button', {name: 'Delete Buy oat milk'}).click();
  await expect(item).toHaveCount(0);
  await expect(page.locator('#todo-counts')).toHaveText('1 item left · 1 done');
});

test('server validation error is shown as a toast', async ({page}) => {
  await page.goto('/');
  const input = page.getByLabel('New todo');
  // bypass the browser's own `required` check to reach the server
  await input.evaluate((el: HTMLInputElement) => el.removeAttribute('required'));
  await input.fill('   ');
  await input.press('Enter');
  await expect(page.getByRole('alert')).toContainText('title is required');
  await expect(page.locator('#todo-list .todo-item')).toHaveCount(3);
});

test('filters and clear completed', async ({page}) => {
  await page.goto('/?filter=done');
  await expect(page.locator('#todo-list .todo-item')).toHaveCount(1);

  await page.getByRole('button', {name: 'Clear completed'}).click();
  await expect(page.locator('#todo-list .todo-item')).toHaveCount(0);

  await page.getByRole('link', {name: 'all'}).click();
  await expect(page).toHaveURL(/\/$/);
  await expect(page.locator('#todo-list .todo-item')).toHaveCount(2);
});
