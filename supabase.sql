-- Optional: cloud saving for Stuyou OS. Run this in the SQL editor of your own Supabase project.
create table public.os_saves (
  user_id uuid primary key default auth.uid() references auth.users(id) on delete cascade,
  data jsonb not null check (jsonb_typeof(data) = 'object' and octet_length(data::text) <= 5000000),
  rev bigint not null default 1,
  updated_at timestamptz not null default now()
);
alter table public.os_saves enable row level security;
revoke all on public.os_saves from anon, authenticated;
grant select, insert, update, delete on public.os_saves to authenticated;
create policy "os_saves read own" on public.os_saves for select to authenticated using ((select auth.uid()) = user_id);
create policy "os_saves insert own" on public.os_saves for insert to authenticated with check ((select auth.uid()) = user_id);
create policy "os_saves update own" on public.os_saves for update to authenticated using ((select auth.uid()) = user_id) with check ((select auth.uid()) = user_id);
create policy "os_saves delete own" on public.os_saves for delete to authenticated using ((select auth.uid()) = user_id);
