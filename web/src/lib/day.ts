function dateKey(date: Date): string {
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

export const today = dateKey(new Date());

export function daysAgo(days: number): string {
    const date = new Date();
    date.setDate(date.getDate() - days);
    return dateKey(date);
}
