import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

/** Single class-merge point: clsx joins, tailwind-merge resolves conflicts. */
export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}
