import { WorkoutFeedback } from "../types";

// "12min 5s", ou "1h 5min" a partir de 60 minutos
export const formatDuration = (seconds: number): string => {
  const mins = Math.floor(seconds / 60);
  const secs = seconds % 60;
  if (mins >= 60) {
    const hours = Math.floor(mins / 60);
    const remainMins = mins % 60;
    return `${hours}h ${remainMins}min`;
  }
  return `${mins}min ${secs}s`;
};

export const formatDate = (iso: string): string =>
  new Date(iso).toLocaleDateString("pt-BR", {
    day: "2-digit",
    month: "long",
    year: "numeric",
  });

const FEEDBACK_LABELS: Record<WorkoutFeedback, string> = {
  light: "Leve",
  ok: "Ok",
  heavy: "Pesado",
};

export const getFeedbackLabel = (feedback: WorkoutFeedback | null): string =>
  feedback ? FEEDBACK_LABELS[feedback] : "sem feedback";
