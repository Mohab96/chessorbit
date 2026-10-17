-- Training can now draw puzzles from the user's own critical moments. Those
-- attempts are recorded against ids shaped "moment:{game_id}:{ply}", which do
-- not exist in the puzzles table, so the foreign key has to go.
ALTER TABLE puzzle_attempts DROP CONSTRAINT IF EXISTS puzzle_attempts_puzzle_id_fkey;
