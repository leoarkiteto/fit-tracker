import React, {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  ReactNode,
} from "react";
import {
  ActiveSession,
  CompletedWorkoutRecord,
  ExerciseEffort,
  SessionExercise,
  SessionSet,
  Workout,
  WorkoutFeedback,
} from "../types";
import {
  saveActiveSession,
  loadActiveSession,
  clearActiveSession,
} from "../storage";
import { generateId } from "../utils/generateId";
import { useApp } from "./AppContext";

// Lançado por finishSession quando a sessão não tem nenhuma série executada.
// Nenhuma requisição é feita; a UI explica e oferece descartar a sessão.
export class NoSetsRecordedError extends Error {
  constructor() {
    super("No sets recorded in the active session");
    this.name = "NoSetsRecordedError";
    Object.setPrototypeOf(this, NoSetsRecordedError.prototype);
  }
}

export const isNoSetsRecordedError = (
  err: unknown
): err is NoSetsRecordedError => err instanceof NoSetsRecordedError;

// Normaliza uma sessão persistida: sessões antigas não têm `effort`
const EFFORT_VALUES: ExerciseEffort[] = ["easy", "moderate", "hard"];
const normalizeSession = (stored: ActiveSession): ActiveSession => ({
  ...stored,
  exercises: stored.exercises.map((e) => ({
    ...e,
    effort: EFFORT_VALUES.includes(e.effort as ExerciseEffort)
      ? (e.effort as ExerciseEffort)
      : null,
  })),
});

// Só exercícios com carga planejada recebem esforço
export const hasPlannedLoad = (
  exercise: Pick<SessionExercise, "plannedWeight">
): boolean => exercise.plannedWeight !== null && exercise.plannedWeight > 0;

type SetPatch = Partial<Pick<SessionSet, "reps" | "weight" | "toFailure">>;

interface WorkoutSessionContextType {
  activeSession: ActiveSession | null;
  isRestoring: boolean;
  // Cria a sessão com o snapshot do treino; substitui qualquer sessão existente
  // (quem chama deve confirmar antes)
  startSession: (workout: Workout) => Promise<void>;
  recordSet: (
    exerciseId: string,
    set: Omit<SessionSet, "setNumber">
  ) => Promise<void>;
  updateSet: (
    exerciseId: string,
    setNumber: number,
    patch: SetPatch
  ) => Promise<void>;
  // Define ou limpa (null) o esforço do exercício; persiste com a sessão
  setEffort: (
    exerciseId: string,
    effort: ExerciseEffort | null
  ) => Promise<void>;
  discardSession: () => Promise<void>;
  // Rejeita com NoSetsRecordedError (sem requisição) se não há séries; em erro
  // da API mantém a sessão e relança o erro
  // Resolve com o registro salvo
  finishSession: (feedback: WorkoutFeedback) => Promise<CompletedWorkoutRecord>;
}

const WorkoutSessionContext = createContext<
  WorkoutSessionContextType | undefined
>(undefined);

export const WorkoutSessionProvider: React.FC<{ children: ReactNode }> = ({
  children,
}) => {
  const { profileId, isLoading, completeWorkout } = useApp();

  const [session, setSession] = useState<ActiveSession | null>(null);
  const [restoredFor, setRestoredFor] = useState<string | null>(null);

  // Último estado persistido. Toda mutação lê e escreve aqui dentro da fila,
  // então uma correção logo após um registro nunca grava um estado antigo.
  const sessionRef = useRef<ActiveSession | null>(null);
  const queueRef = useRef<Promise<void>>(Promise.resolve());
  const profileIdRef = useRef<string | null>(profileId);
  const completeWorkoutRef = useRef(completeWorkout);
  profileIdRef.current = profileId;
  completeWorkoutRef.current = completeWorkout;

  // Executa as tarefas uma a uma, na ordem de chamada; uma falha não trava a fila
  const enqueue = useCallback(<T,>(task: () => Promise<T>): Promise<T> => {
    const run = queueRef.current.then(task);
    queueRef.current = run.then(
      () => undefined,
      () => undefined
    );
    return run;
  }, []);

  // Grava no AsyncStorage e só então atualiza ref e estado
  const commit = useCallback(
    (updater: (prev: ActiveSession | null) => ActiveSession | null) =>
      enqueue(async () => {
        const prev = sessionRef.current;
        const next = updater(prev);
        if (next === prev) return;
        if (next) {
          await saveActiveSession(next);
        } else {
          await clearActiveSession();
        }
        sessionRef.current = next;
        setSession(next);
      }),
    [enqueue]
  );

  // Restaura ao abrir o app / quando o perfil fica disponível
  useEffect(() => {
    let cancelled = false;

    if (!profileId) {
      setRestoredFor(null);
      // Sem perfil: nada é exposto. O armazenamento é mantido; a sessão só
      // reaparece para o mesmo perfil.
      enqueue(async () => {
        sessionRef.current = null;
        setSession(null);
      });
      return;
    }

    enqueue(async () => {
      const stored = await loadActiveSession();
      const next =
        stored && stored.profileId === profileId
          ? normalizeSession(stored)
          : null;
      sessionRef.current = next;
      setSession(next);
    })
      .catch((err) => {
        console.error("Error restoring active session:", err);
      })
      .finally(() => {
        if (!cancelled) setRestoredFor(profileId);
      });

    return () => {
      cancelled = true;
    };
  }, [profileId, enqueue]);

  const startSession = useCallback(
    (workout: Workout) => {
      const currentProfileId = profileIdRef.current;
      if (!currentProfileId) {
        return Promise.reject(
          new Error("Perfil não carregado. Não foi possível iniciar o treino.")
        );
      }
      const next: ActiveSession = {
        id: generateId(),
        profileId: currentProfileId,
        workoutId: workout.id,
        workoutName: workout.name,
        startedAt: new Date().toISOString(),
        exercises: workout.exercises.map((e) => ({
          exerciseId: e.id,
          name: e.name,
          muscleGroup: e.muscleGroup,
          plannedSets: e.sets,
          plannedReps: e.reps,
          plannedWeight: e.weight,
          restSeconds: e.restSeconds,
          sets: [],
          effort: null,
        })),
      };
      return commit(() => next);
    },
    [commit]
  );

  const recordSet = useCallback(
    (exerciseId: string, set: Omit<SessionSet, "setNumber">) =>
      commit((prev) => {
        if (!prev) throw new Error("Nenhuma sessão em andamento.");
        if (!prev.exercises.some((e) => e.exerciseId === exerciseId)) {
          throw new Error("Exercício não pertence à sessão em andamento.");
        }
        return {
          ...prev,
          exercises: prev.exercises.map((e) =>
            e.exerciseId === exerciseId
              ? {
                  ...e,
                  sets: [...e.sets, { ...set, setNumber: e.sets.length + 1 }],
                }
              : e
          ),
        };
      }),
    [commit]
  );

  const updateSet = useCallback(
    (exerciseId: string, setNumber: number, patch: SetPatch) =>
      commit((prev) => {
        if (!prev) throw new Error("Nenhuma sessão em andamento.");
        const exercise = prev.exercises.find((e) => e.exerciseId === exerciseId);
        if (!exercise || !exercise.sets.some((s) => s.setNumber === setNumber)) {
          throw new Error("Série não encontrada na sessão em andamento.");
        }
        return {
          ...prev,
          exercises: prev.exercises.map((e) =>
            e.exerciseId === exerciseId
              ? {
                  ...e,
                  sets: e.sets.map((s) =>
                    s.setNumber === setNumber ? { ...s, ...patch } : s
                  ),
                }
              : e
          ),
        };
      }),
    [commit]
  );

  const setEffort = useCallback(
    (exerciseId: string, effort: ExerciseEffort | null) =>
      commit((prev) => {
        if (!prev) throw new Error("Nenhuma sessão em andamento.");
        const exercise = prev.exercises.find((e) => e.exerciseId === exerciseId);
        if (!exercise) {
          throw new Error("Exercício não pertence à sessão em andamento.");
        }
        if (effort !== null && !hasPlannedLoad(exercise)) {
          throw new Error("Exercício sem carga planejada não recebe esforço.");
        }
        if (exercise.effort === effort) return prev;
        return {
          ...prev,
          exercises: prev.exercises.map((e) =>
            e.exerciseId === exerciseId ? { ...e, effort } : e
          ),
        };
      }),
    [commit]
  );

  const discardSession = useCallback(() => commit(() => null), [commit]);

  const finishSession = useCallback(
    (feedback: WorkoutFeedback) =>
      // Na fila: lê o estado mais recente e nenhuma mutação entra durante o envio
      enqueue(async () => {
        const current = sessionRef.current;
        if (!current) throw new Error("Nenhuma sessão em andamento.");

        if (!current.exercises.some((e) => e.sets.length > 0)) {
          throw new NoSetsRecordedError();
        }

        const durationSeconds = Math.max(
          0,
          Math.round((Date.now() - new Date(current.startedAt).getTime()) / 1000)
        );

        // Em erro, completeWorkout rejeita e a sessão permanece intacta
        const record = await completeWorkoutRef.current({
          workoutId: current.workoutId,
          durationSeconds,
          sessionId: current.id,
          feedback,
          exercises: current.exercises.map((e) => {
            const skipped = e.sets.length === 0;
            // O servidor recusa esforço em exercício pulado ou sem carga planejada
            const sendEffort =
              e.effort !== null &&
              !skipped &&
              hasPlannedLoad(e) &&
              e.sets.some((s) => !s.isExtra && s.plannedWeight !== null);
            return {
              exerciseId: e.exerciseId,
              name: e.name,
              muscleGroup: e.muscleGroup,
              skipped,
              plannedSets: e.plannedSets,
              ...(sendEffort && e.effort !== null ? { effort: e.effort } : {}),
              sets: e.sets,
            };
          }),
        });

        // Só depois que o registro voltou: limpa estado e armazenamento.
        // O estado sai primeiro; se o armazenamento falhar, um reenvio da mesma
        // sessão é idempotente no servidor (sessionId).
        sessionRef.current = null;
        setSession(null);
        try {
          await clearActiveSession();
        } catch (err) {
          console.error("Error clearing finished session:", err);
        }
        return record;
      }),
    [enqueue]
  );

  // Só expõe a sessão do perfil atual
  const activeSession =
    session && profileId && session.profileId === profileId ? session : null;

  const isRestoring = isLoading || (profileId !== null && restoredFor !== profileId);

  const value = useMemo(
    () => ({
      activeSession,
      isRestoring,
      startSession,
      recordSet,
      updateSet,
      setEffort,
      discardSession,
      finishSession,
    }),
    [
      activeSession,
      isRestoring,
      startSession,
      recordSet,
      updateSet,
      setEffort,
      discardSession,
      finishSession,
    ]
  );

  return (
    <WorkoutSessionContext.Provider value={value}>
      {children}
    </WorkoutSessionContext.Provider>
  );
};

export const useWorkoutSession = (): WorkoutSessionContextType => {
  const context = useContext(WorkoutSessionContext);
  if (!context) {
    throw new Error(
      "useWorkoutSession must be used within a WorkoutSessionProvider"
    );
  }
  return context;
};
