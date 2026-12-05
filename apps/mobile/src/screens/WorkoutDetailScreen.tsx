import React, { useCallback, useEffect, useRef, useState } from "react";
import {
  View,
  Text,
  StyleSheet,
  ScrollView,
  TouchableOpacity,
  Alert,
  ActivityIndicator,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { Ionicons } from "@expo/vector-icons";
import {
  useNavigation,
  useRoute,
  useFocusEffect,
  RouteProp,
} from "@react-navigation/native";
import { NativeStackNavigationProp } from "@react-navigation/native-stack";

import { useApp } from "../context/AppContext";
import { useWorkoutSession } from "../context/WorkoutSessionContext";
import { useDiscardSessionAndLeave } from "../hooks";
import {
  Button,
  Card,
  LoadSuggestionBanner,
  LoadChangeIndicator,
  RecentExecutions,
  WorkoutHero,
  WorkoutSessionView,
} from "../components";
import { colors, spacing, borderRadius, typography } from "../theme";
import { RootStackParamList } from "../navigation/types";
import {
  WORKOUT_GOALS,
  DAYS_OF_WEEK,
  MUSCLE_GROUPS,
  LoadSuggestion,
} from "../types";
import { ApiError, loadSuggestionsApi } from "../services/api";
import { formatWeightKg } from "../utils";

const RESUME_PROMPT_AFTER_MS = 12 * 60 * 60 * 1000;

// "há quanto tempo" em linguagem natural (sem o "há")
const formatAgo = (ms: number): string => {
  const minutes = Math.floor(Math.max(0, ms) / 60000);
  if (minutes < 1) return "menos de 1 minuto";
  if (minutes < 60) return `${minutes} ${minutes === 1 ? "minuto" : "minutos"}`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} ${hours === 1 ? "hora" : "horas"}`;
  const days = Math.floor(hours / 24);
  return `${days} ${days === 1 ? "dia" : "dias"}`;
};

type WorkoutDetailScreenNavigationProp =
  NativeStackNavigationProp<RootStackParamList>;
type WorkoutDetailScreenRouteProp = RouteProp<
  RootStackParamList,
  "WorkoutDetail"
>;

export const WorkoutDetailScreen: React.FC = () => {
  const navigation = useNavigation<WorkoutDetailScreenNavigationProp>();
  const route = useRoute<WorkoutDetailScreenRouteProp>();
  const { profileId, workouts, deleteWorkout, isWorkoutCompletedToday, refreshData } =
    useApp();
  const {
    activeSession,
    isRestoring,
    startSession,
    discardSession,
  } = useWorkoutSession();

  const { workoutId } = route.params;
  const workout = workouts.find((w) => w.id === workoutId);
  const alreadyCompletedToday = workout
    ? isWorkoutCompletedToday(workout.id)
    : false;

  // Modo sessão: há sessão em andamento deste treino. Renderiza do snapshot,
  // então funciona mesmo que o Treino não exista mais.
  const session =
    activeSession && activeSession.workoutId === workoutId
      ? activeSession
      : null;

  // Sessão para a qual a pergunta "continuar?" já foi feita nesta tela
  const promptedSessionRef = useRef<string | null>(null);
  // Sessão iniciada nesta própria tela: não pergunta se quer continuar
  const startedHereRef = useRef(false);

  const { discardAndLeave } = useDiscardSessionAndLeave(!!workout);

  // Sugestões de carga pendentes, por exercício
  const [suggestions, setSuggestions] = useState<LoadSuggestion[]>([]);
  const [busySuggestionId, setBusySuggestionId] = useState<string | null>(null);

  // Sugestões aceitas ainda em vigor (indicador de carga alterada)
  const [appliedSuggestions, setAppliedSuggestions] = useState<
    LoadSuggestion[]
  >([]);

  const loadSuggestions = useCallback(async (): Promise<void> => {
    if (!profileId) return;
    try {
      setSuggestions(await loadSuggestionsApi.list(profileId, workoutId));
    } catch (err) {
      // Sugestões são opcionais: falha ao buscar não bloqueia a tela
      console.error("Error loading load suggestions:", err);
    }
    try {
      setAppliedSuggestions(
        await loadSuggestionsApi.listApplied(profileId, workoutId)
      );
    } catch (err) {
      console.error("Error loading applied load suggestions:", err);
      setAppliedSuggestions([]);
    }
  }, [profileId, workoutId]);

  // Ao voltar de um treino finalizado, mostra as sugestões recém-criadas
  useFocusEffect(
    useCallback(() => {
      loadSuggestions();
    }, [loadSuggestions])
  );

  // O fim da sessão acontece nesta mesma tela (sem perder/ganhar foco), então
  // busca de novo quando a sessão deste treino sai de ativa para nenhuma.
  // finishSession só limpa a sessão depois que o servidor gravou a execução.
  const hasSession = session !== null;
  const hadSessionRef = useRef(hasSession);
  useEffect(() => {
    if (hadSessionRef.current && !hasSession) {
      loadSuggestions();
    }
    hadSessionRef.current = hasSession;
  }, [hasSession, loadSuggestions]);

  const handleSuggestionDecision = async (
    suggestion: LoadSuggestion,
    decision: "accept" | "reject"
  ) => {
    if (!profileId || busySuggestionId) return;
    setBusySuggestionId(suggestion.id);
    try {
      if (decision === "accept") {
        await loadSuggestionsApi.accept(profileId, workoutId, suggestion.id);
        // Tira o banner já, mesmo que a nova busca abaixo falhe
        setSuggestions((prev) => prev.filter((s) => s.id !== suggestion.id));
        // Atualiza a carga planejada e o indicador de carga alterada no card
        await Promise.all([loadSuggestions(), refreshData()]);
        return;
      } else {
        await loadSuggestionsApi.reject(profileId, workoutId, suggestion.id);
      }
      setSuggestions((prev) => prev.filter((s) => s.id !== suggestion.id));
    } catch (err) {
      const conflict = err instanceof ApiError && err.status === 409;
      Alert.alert(
        conflict
          ? "Sugestão indisponível"
          : decision === "accept"
            ? "Não foi possível aceitar a sugestão"
            : "Não foi possível recusar a sugestão",
        conflict
          ? "Esta sugestão não está mais válida (já foi decidida ou a carga do exercício mudou)."
          : err instanceof Error
            ? err.message
            : "Tente novamente."
      );
      if (conflict) {
        await Promise.all([loadSuggestions(), refreshData()]);
      }
    } finally {
      setBusySuggestionId(null);
    }
  };

  // Pergunta, uma vez por sessão, se quer continuar ao abrir o treino
  useEffect(() => {
    if (isRestoring || !session) return;
    if (promptedSessionRef.current === session.id) return;
    promptedSessionRef.current = session.id;

    if (startedHereRef.current) {
      startedHereRef.current = false;
      return;
    }

    const elapsedMs = Date.now() - new Date(session.startedAt).getTime();
    const message =
      elapsedMs > RESUME_PROMPT_AFTER_MS
        ? `${session.workoutName}\n\nEste treino começou há ${formatAgo(elapsedMs)}.`
        : session.workoutName;

    Alert.alert(
      "Continuar treino em andamento?",
      message,
      [
        { text: "Continuar" },
        {
          text: "Descartar",
          style: "destructive",
          onPress: discardAndLeave,
        },
      ],
      { cancelable: false }
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isRestoring, session?.id]);

  if (isRestoring) {
    return (
      <SafeAreaView style={styles.container}>
        <View style={styles.errorContainer}>
          <ActivityIndicator size="large" color={colors.primary} />
        </View>
      </SafeAreaView>
    );
  }

  if (!workout && !session) {
    return (
      <SafeAreaView style={styles.container}>
        <View style={styles.errorContainer}>
          <Text style={styles.errorText}>Treino não encontrado</Text>
          <Button title="Voltar" onPress={() => navigation.goBack()} />
        </View>
      </SafeAreaView>
    );
  }

  const goal = workout
    ? WORKOUT_GOALS.find((g) => g.key === workout.goal)
    : undefined;

  const getGradientColors = (): [string, string] => {
    switch (workout?.goal) {
      case "hypertrophy":
        return ["#FF6B6B", "#FF8E8E"];
      case "strength":
        return ["#4ECDC4", "#6EE7DF"];
      case "endurance":
        return ["#45B7D1", "#6DD5ED"];
      case "weight_loss":
        return ["#96CEB4", "#B8E4CC"];
      case "maintenance":
        return ["#DDA0DD", "#EBC4EB"];
      default:
        return [colors.primary, colors.primaryLight];
    }
  };

  const getDaysLabel = () => {
    if (!workout) return "";
    return workout.days
      .map((d) => {
        const day = DAYS_OF_WEEK.find((dw) => dw.key === d);
        return day?.short || d;
      })
      .join(", ");
  };

  const getMuscleGroupInfo = (muscleGroup: string) => {
    return MUSCLE_GROUPS.find((g) => g.key === muscleGroup);
  };

  const totalExercises = workout?.exercises.length ?? 0;
  const totalSets = workout?.exercises.reduce((acc, e) => acc + e.sets, 0) ?? 0;
  const estimatedMinutes = totalExercises * 5;

  const title = workout?.name ?? "";

  const handleDelete = () => {
    if (!workout) return;
    Alert.alert(
      "Excluir Treino",
      session
        ? "Tem certeza que deseja excluir este treino? O treino em andamento continua e pode ser finalizado normalmente."
        : "Tem certeza que deseja excluir este treino? Esta ação não pode ser desfeita.",
      [
        { text: "Cancelar", style: "cancel" },
        {
          text: "Excluir",
          style: "destructive",
          onPress: async () => {
            await deleteWorkout(workout.id);
            // Com sessão em andamento a tela continua, rodando do snapshot
            if (!session) navigation.goBack();
          },
        },
      ]
    );
  };

  const startNewSession = async () => {
    if (!workout) return;
    startedHereRef.current = true;
    try {
      await startSession(workout);
    } catch (err) {
      startedHereRef.current = false;
      Alert.alert(
        "Não foi possível iniciar o treino",
        err instanceof Error ? err.message : "Tente novamente."
      );
    }
  };

  const handleStartWorkout = () => {
    if (!workout) return;

    // Outra sessão em andamento (a deste treino já é o modo sessão)
    if (activeSession) {
      const ago = formatAgo(
        Date.now() - new Date(activeSession.startedAt).getTime()
      );
      Alert.alert(
        "Treino em andamento",
        `Você tem um treino em andamento (${activeSession.workoutName}, iniciado há ${ago}). Continuar esse treino ou descartar e iniciar este?`,
        [
          {
            text: "Continuar",
            onPress: () => {
              // Já perguntamos aqui: a tela do outro treino não repete a pergunta
              promptedSessionRef.current = activeSession.id;
              navigation.navigate("WorkoutDetail", {
                workoutId: activeSession.workoutId,
              });
            },
          },
          {
            text: "Descartar e iniciar",
            style: "destructive",
            onPress: async () => {
              try {
                await discardSession();
              } catch (err) {
                Alert.alert(
                  "Não foi possível descartar",
                  err instanceof Error ? err.message : "Tente novamente."
                );
                return;
              }
              await startNewSession();
            },
          },
          { text: "Cancelar", style: "cancel" },
        ]
      );
      return;
    }

    startNewSession();
  };

  // Editar/excluir precisam do Treino; somem se ele não existe mais
  const heroActions = workout ? (
    <View style={styles.heroActions}>
      <TouchableOpacity
        onPress={() =>
          navigation.navigate("WorkoutForm", { workoutId: workout.id })
        }
        style={styles.heroAction}
      >
        <Ionicons name="pencil" size={20} color={colors.white} />
      </TouchableOpacity>
      <TouchableOpacity onPress={handleDelete} style={styles.heroAction}>
        <Ionicons name="trash" size={20} color={colors.white} />
      </TouchableOpacity>
    </View>
  ) : null;

  // Últimas execuções: sempre que o Treino existe, em ambos os modos
  const recentExecutions = workout ? (
    <RecentExecutions workoutId={workout.id} />
  ) : null;

  if (session) {
    return (
      <WorkoutSessionView
        session={session}
        workoutExists={!!workout}
        goal={workout?.goal}
        heroColors={getGradientColors()}
        heroActions={heroActions}
        footer={recentExecutions}
      />
    );
  }

  return (
    <SafeAreaView style={styles.container} edges={["top"]}>
      <ScrollView showsVerticalScrollIndicator={false}>
        <WorkoutHero
          gradientColors={getGradientColors()}
          title={title}
          onBack={() => navigation.goBack()}
          actions={heroActions}
          goalLabel={goal?.label}
          description={workout?.description}
          stats={[
            { icon: "barbell-outline", value: totalExercises, label: "Exercícios" },
            { icon: "layers-outline", value: totalSets, label: "Séries" },
            { icon: "time-outline", value: estimatedMinutes, label: "Minutos" },
          ]}
        />

        {/* Schedule */}
        {workout && (
          <View style={styles.section}>
            <Text style={styles.sectionTitle}>Programação</Text>
            <Card style={styles.scheduleCard}>
              <Ionicons
                name="calendar-outline"
                size={24}
                color={getGradientColors()[0]}
              />
              <View style={styles.scheduleContent}>
                <Text style={styles.scheduleLabel}>Dias da Semana</Text>
                <Text style={styles.scheduleDays}>{getDaysLabel()}</Text>
              </View>
            </Card>
          </View>
        )}

        {/* Exercises */}
        <View style={styles.section}>
          <Text style={styles.sectionTitle}>Exercícios</Text>

          {workout?.exercises.map((exercise, index) => {
            const muscleGroup = getMuscleGroupInfo(exercise.muscleGroup);
            const suggestion = suggestions.find(
              (s) => s.exerciseId === exercise.id
            );
            const applied = appliedSuggestions.find(
              (s) => s.exerciseId === exercise.id
            );

            return (
              <View
                key={exercise.id || `exercise-${index}`}
                style={styles.exerciseCard}
              >
                <View style={styles.exerciseRow}>
                  <View
                    style={[
                      styles.exerciseNumber,
                      { backgroundColor: muscleGroup?.color || colors.primary },
                    ]}
                  >
                    <Text style={styles.exerciseNumberText}>{index + 1}</Text>
                  </View>

                  <View style={styles.exerciseInfo}>
                    <Text style={styles.exerciseName}>{exercise.name}</Text>
                    <Text style={styles.exerciseDetails}>
                      {muscleGroup?.label} • {exercise.sets}×{exercise.reps}
                      {exercise.weight
                        ? ` • ${formatWeightKg(exercise.weight)}`
                        : ""}
                    </Text>
                    {applied && <LoadChangeIndicator suggestion={applied} />}
                  </View>
                </View>

                {suggestion && (
                  <LoadSuggestionBanner
                    suggestion={suggestion}
                    busy={busySuggestionId !== null}
                    onAccept={() =>
                      handleSuggestionDecision(suggestion, "accept")
                    }
                    onReject={() =>
                      handleSuggestionDecision(suggestion, "reject")
                    }
                  />
                )}
              </View>
            );
          })}
        </View>

        {recentExecutions}

        <View style={{ height: 100 }} />
      </ScrollView>

      {/* Footer Button */}
      <View style={styles.footer}>
        {alreadyCompletedToday ? (
          <View style={styles.completedTodayBanner}>
            <Ionicons name="checkmark-circle" size={24} color={colors.success} />
            <Text style={styles.completedTodayText}>
              Treino já concluído hoje!
            </Text>
          </View>
        ) : (
          <Button
            title="Iniciar Treino"
            onPress={handleStartWorkout}
            fullWidth
            icon={<Ionicons name="play" size={20} color={colors.white} />}
          />
        )}
      </View>
    </SafeAreaView>
  );
};

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
  },
  errorContainer: {
    flex: 1,
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.lg,
  },
  errorText: {
    fontSize: typography.lg,
    color: colors.textSecondary,
  },
  heroActions: {
    position: "absolute",
    top: spacing.md,
    right: spacing.lg,
    flexDirection: "row",
    gap: spacing.sm,
  },
  heroAction: {
    width: 40,
    height: 40,
    alignItems: "center",
    justifyContent: "center",
    backgroundColor: "rgba(255,255,255,0.2)",
    borderRadius: borderRadius.full,
  },
  section: {
    paddingHorizontal: spacing.lg,
    marginTop: spacing.lg,
  },
  sectionTitle: {
    fontSize: typography.lg,
    fontWeight: typography.bold,
    color: colors.textPrimary,
    marginBottom: spacing.md,
  },
  scheduleCard: {
    flexDirection: "row",
    alignItems: "center",
    padding: spacing.lg,
    gap: spacing.md,
  },
  scheduleContent: {
    flex: 1,
  },
  scheduleLabel: {
    fontSize: typography.xs,
    color: colors.textSecondary,
  },
  scheduleDays: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
    marginTop: spacing.xs,
  },
  exerciseCard: {
    backgroundColor: colors.surface,
    borderRadius: borderRadius.lg,
    padding: spacing.md,
    marginBottom: spacing.sm,
  },
  exerciseRow: {
    flexDirection: "row",
    alignItems: "center",
  },
  exerciseNumber: {
    width: 40,
    height: 40,
    borderRadius: borderRadius.full,
    alignItems: "center",
    justifyContent: "center",
  },
  exerciseNumberText: {
    fontSize: typography.md,
    fontWeight: typography.bold,
    color: colors.white,
  },
  exerciseInfo: {
    flex: 1,
    marginLeft: spacing.md,
  },
  exerciseName: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
  },
  exerciseDetails: {
    fontSize: typography.sm,
    color: colors.textSecondary,
    marginTop: spacing.xs,
  },
  footer: {
    position: "absolute",
    bottom: 0,
    left: 0,
    right: 0,
    padding: spacing.lg,
    backgroundColor: colors.surface,
    borderTopWidth: 1,
    borderTopColor: colors.border,
  },
  completedTodayBanner: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.sm,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.lg,
    backgroundColor: `${colors.success}15`,
    borderRadius: borderRadius.lg,
    borderWidth: 1,
    borderColor: colors.success,
  },
  completedTodayText: {
    fontSize: typography.md,
    fontWeight: typography.semibold,
    color: colors.success,
  },
});
