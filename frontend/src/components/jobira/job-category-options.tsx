import { JOB_CATEGORIES } from "@/lib/services";

// <option>s for a job category <select>. A value that isn't in the list (an
// older job, say) is kept as its own option so editing doesn't change it.
export function JobCategoryOptions({ current }: { current?: string }) {
  const known = JOB_CATEGORIES.some((group) => (group.options as readonly string[]).includes(current ?? ""));
  return (
    <>
      {current && !known && <option value={current}>{current}</option>}
      {JOB_CATEGORIES.map((group) => (
        <optgroup key={group.group} label={group.group}>
          {group.options.map((option) => (
            <option key={option}>{option}</option>
          ))}
        </optgroup>
      ))}
    </>
  );
}
